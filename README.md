# Intelligent Mail Assistant

An AI-powered Python script that automatically checks a Gmail inbox, classifies emails using a local LLM, and generates context-aware replies. The script can check for new mail in a continuous loop.

## Features

- **Professional Project Structure:** Organized for scalability and maintainability.
- **Secure Gmail Integration:** Uses the official Gmail API with OAuth 2.0.
- **AI-Powered Triage:** Leverages a local LLM (via Ollama) to classify email intent.
- **Context-Aware Replies:** Answers questions by retrieving information from a personal knowledge base (RAG).
- **Safe Auto-Sending:** Mandatory command-line confirmation before sending.
- **Continuous Operation:** Worker mode to check for new emails periodically.

## Project Structure

```
.
├── app/
│   ├── api/          # API endpoints (if applicable)
│   ├── core/         # Core logic
│   ├── services/     # External services (Gmail, LLM, RAG)
│   ├── utils/        # Utility functions
│   ├── main.py       # FastAPI entry point
│   └── worker.py     # Background worker entry point
├── data/             # Data storage (Notes, Vector DB)
├── scripts/          # Helper scripts
├── .env              # Environment variables
└── requirements.txt  # Dependencies
```

## Setup & Installation

1.  **Clone the Repository:**
    ```bash
    git clone <repository_url>
    cd <repository_folder>
    ```

2.  **Create and Activate a Virtual Environment:**
    ```bash
    python3 -m venv venv
    source venv/bin/activate  # On Windows: venv\Scripts\activate
    ```

3.  **Install Dependencies:**
    ```bash
    pip install -r requirements.txt
    ```

4.  **Configuration:**
    - Copy `.env.example` to `.env`:
      ```bash
      cp .env.example .env
      ```
    - Edit `.env` to configure your settings (Model name, file paths, etc.).

5.  **Set Up Google API Credentials:**
    - Place your `credentials.json` in the project root (or update path in `.env`).

6.  **Create Knowledge Base:**
    - Add your notes to `data/my_notes.txt`.
    - Run the creation script:
      ```bash
      python -m scripts.create_knowledge_base
      ```

## How to Run

### Run the Background Worker (CLI Loop)
To run the continuous mail checker:
```bash
python -m app.worker
```

### Run the API Server
To run the FastAPI server (for programmatic access):
```bash
python -m app.main
```
The API will be available at `http://127.0.0.1:8000/docs`.

## Development

- **Adding a new service:** Add a module in `app/services/`.
- **Changing the LLM:** Update `OLLAMA_MODEL` in `.env`.
