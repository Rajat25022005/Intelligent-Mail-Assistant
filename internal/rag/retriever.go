package rag

import (
	"bufio"
	"context"
	"math"
	"os"
	"sort"
	"strings"
	"unicode"

	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/domain"
)

// RetrieveRequest mirrors Nexus-chat's proto/rag/rag.proto RetrieveRequest.
type RetrieveRequest struct {
	Query       string
	TenantID    string
	WorkspaceID string
	GroupID     string
	ChatID      string
	TopK        int
	MinScore    float32
}

// Retriever abstracts local ACL-tagged knowledge retrieval and Nexus-chat's nexus-rag service.
type Retriever interface {
	Retrieve(ctx context.Context, req RetrieveRequest) ([]domain.RAGChunk, error)
	Index(ctx context.Context, req RetrieveRequest, content, source, sensitivity string) error
}

// LocalKnowledgeRetriever reads tagged notes from disk (e.g. "[public] ...", "[private] ...")
// and filters results strictly by MinScore so irrelevant docs are never injected.
type LocalKnowledgeRetriever struct {
	docs []localDoc
}

type localDoc struct {
	content     string
	source      string
	sensitivity string
	tokens      map[string]int
}

// NewLocalKnowledgeRetriever loads a line-oriented knowledge file with optional [public]/[internal]/[private] tags.
func NewLocalKnowledgeRetriever(path string) (*LocalKnowledgeRetriever, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	r := &LocalKnowledgeRetriever{}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		sens, content := parseSensitivityPrefix(line)
		r.docs = append(r.docs, localDoc{
			content:     content,
			source:      path,
			sensitivity: sens,
			tokens:      tokenize(content),
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *LocalKnowledgeRetriever) Retrieve(_ context.Context, req RetrieveRequest) ([]domain.RAGChunk, error) {
	qTokens := tokenize(req.Query)
	if len(qTokens) == 0 {
		return nil, nil
	}
	topK := req.TopK
	if topK <= 0 {
		topK = 3
	}

	var hits []domain.RAGChunk
	for _, doc := range r.docs {
		score := cosineSimilarity(qTokens, doc.tokens)
		if score < req.MinScore {
			continue
		}
		hits = append(hits, domain.RAGChunk{
			Content:     doc.content,
			Score:       score,
			Source:      doc.source,
			Sensitivity: doc.sensitivity,
		})
	}

	sort.Slice(hits, func(i, j int) bool {
		return hits[i].Score > hits[j].Score
	})
	if len(hits) > topK {
		hits = hits[:topK]
	}
	return hits, nil
}

func (r *LocalKnowledgeRetriever) Index(_ context.Context, _ RetrieveRequest, content, source, sensitivity string) error {
	if sensitivity == "" {
		sensitivity = domain.SensitivityPublic
	}
	r.docs = append(r.docs, localDoc{
		content:     content,
		source:      source,
		sensitivity: sensitivity,
		tokens:      tokenize(content),
	})
	return nil
}

func parseSensitivityPrefix(line string) (string, string) {
	lower := strings.ToLower(line)
	for _, tag := range []string{domain.SensitivityPrivate, domain.SensitivityInternal, domain.SensitivityPublic} {
		prefix := "[" + tag + "]"
		if strings.HasPrefix(lower, prefix) {
			return tag, strings.TrimSpace(line[len(prefix):])
		}
	}
	return domain.SensitivityPublic, line
}

var stopWords = map[string]bool{
	"the": true, "is": true, "for": true, "and": true, "with": true, "are": true,
	"what": true, "who": true, "when": true, "can": true, "you": true, "could": true,
	"this": true, "that": true, "from": true, "hi": true, "hello": true, "please": true,
}

func tokenize(text string) map[string]int {
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
	tf := make(map[string]int, len(words))
	for _, w := range words {
		if len(w) <= 1 || stopWords[w] {
			continue
		}
		tf[w]++
	}
	return tf
}

func cosineSimilarity(a, b map[string]int) float32 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	var dot, normA, normB float64
	for k, va := range a {
		normA += float64(va * va)
		if vb, ok := b[k]; ok {
			dot += float64(va * vb)
		}
	}
	for _, vb := range b {
		normB += float64(vb * vb)
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return float32(dot / (math.Sqrt(normA) * math.Sqrt(normB)))
}
