import chromadb
import sys
import os
from pathlib import Path

# Add the project root to sys.path so we can import from app
project_root = Path(__file__).resolve().parent.parent
sys.path.append(str(project_root))

from app.config import config

def main():
    db_path = config.CHROMA_DB_PATH
    # If path is relative, make it relative to project root, not script dir
    if not os.path.isabs(db_path):
        db_path = str(project_root / db_path)

    client = chromadb.PersistentClient(path=db_path)
    collection = client.get_or_create_collection(name="personal_knowledge")

    try:
        # Look for my_notes.txt in data/ directory
        file_path = project_root / 'data' / 'my_notes.txt'

        print(f"Attempting to read knowledge base file from: {file_path}")

        if not file_path.exists():
            # Fallback to older location if user hasn't moved it yet, just in case
            fallback_path = project_root / 'my_notes.txt'
            if fallback_path.exists():
                print(f"File not found in data/, using fallback: {fallback_path}")
                file_path = fallback_path
            else:
                raise FileNotFoundError(f"Could not find my_notes.txt at {file_path}")

        with open(file_path, 'r') as f:
            documents = [line.strip() for line in f.readlines() if line.strip()]

    except FileNotFoundError as e:
        print(f"ERROR: {e}")
        documents = []

    if documents:
        print(f"Adding {len(documents)} documents to the collection...")
        collection.add(
            documents=documents,
            ids=[f"doc_{i}" for i in range(len(documents))]
        )
        print("\nKnowledge base created successfully.")
    else:
        print("No documents found/added.")

    print(f"Total documents in collection: {collection.count()}")

if __name__ == "__main__":
    main()
