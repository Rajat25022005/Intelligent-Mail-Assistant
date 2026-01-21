import os
from dotenv import load_dotenv

# Load environment variables from .env file
load_dotenv()

class Config:
    GMAIL_CREDENTIALS_FILE = os.getenv("GMAIL_CREDENTIALS_FILE", "credentials.json")
    GMAIL_TOKEN_FILE = os.getenv("GMAIL_TOKEN_FILE", "token.json")
    CHROMA_DB_PATH = os.getenv("CHROMA_DB_PATH", "my_knowledge_base")
    OLLAMA_MODEL = os.getenv("OLLAMA_MODEL", "gemma3:4b")

config = Config()
