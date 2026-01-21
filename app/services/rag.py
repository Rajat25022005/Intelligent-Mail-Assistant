import chromadb
from app.config import config

# Initialize ChromaDB client with path from config
client = chromadb.PersistentClient(path=config.CHROMA_DB_PATH)

collection = client.get_or_create_collection(name="personal_knowledge")

def query_rag(query_text):
    """Queries the RAG knowledge base for relevant documents."""
    results = collection.query(
        query_texts=[query_text],
        n_results=2
    )
    if results and results['documents'] and len(results['documents']) > 0:
         return results['documents'][0]
    return []

if __name__ == "__main__":
    query1 = "who is the contact for project phoenix?"
    print(f"Query: {query1}")
    retrieved_docs1 = query_rag(query1)
    print("Retrieved Context:")
    for doc in retrieved_docs1:
        print(f"- {doc}")
