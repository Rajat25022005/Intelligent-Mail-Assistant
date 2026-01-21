import os.path
import base64
from google.auth.transport.requests import Request
from google.oauth2.credentials import Credentials
from google_auth_oauthlib.flow import InstalledAppFlow
from googleapiclient.discovery import build
from googleapiclient.errors import HttpError
from email.mime.text import MIMEText
from app.config import config

SCOPES = [
    "https://www.googleapis.com/auth/gmail.modify",
    "https://www.googleapis.com/auth/calendar.readonly"
]

def get_gmail_service():
    """Shows basic usage of the Gmail API.
    Logs in the user and returns the Gmail API service object.
    """
    creds = None
    # Use config paths
    token_path = config.GMAIL_TOKEN_FILE
    creds_path = config.GMAIL_CREDENTIALS_FILE

    if os.path.exists(token_path):
        creds = Credentials.from_authorized_user_file(token_path, SCOPES)
    
    if not creds or not creds.valid:
        if creds and creds.expired and creds.refresh_token:
            creds.refresh(Request())
        else:
            if not os.path.exists(creds_path):
                print(f"Error: Credentials file not found at {creds_path}")
                return None
                
            flow = InstalledAppFlow.from_client_secrets_file(
                creds_path, SCOPES
            )
            creds = flow.run_local_server(port=0)
        
        # Save the credentials for the next run
        with open(token_path, "w") as token:
            token.write(creds.to_json())

    try:
        service = build("gmail", "v1", credentials=creds)
        return service
    except HttpError as error:
        print(f"An error occurred: {error}")
        return None

def apply_label_to_email(service, user_id, msg_id, label_name):
    """Applies a label to a specific email."""
    try:
        results = service.users().labels().list(userId=user_id).execute()
        labels = results.get('labels', [])
        label_id = None
        for label in labels:
            if label['name'] == label_name:
                label_id = label['id']
                break

        if not label_id:
            print(f"Label '{label_name}' not found. Please create it in Gmail.")
            return

        body = {'addLabelIds': [label_id], 'removeLabelIds': []}
        service.users().messages().modify(userId=user_id, id=msg_id, body=body).execute()
        print(f"Successfully applied label '{label_name}' to message ID {msg_id}")

    except HttpError as error:
        print(f'An error occurred while applying label: {error}')

def get_latest_email(service):
    """Gets the most recent email from the inbox."""
    try:
        results = service.users().messages().list(userId="me", labelIds=["INBOX"], maxResults=1).execute()
        messages = results.get("messages", [])

        if not messages:
            print("No new messages found.")
            return

        msg_id = messages[0]['id']
        message = service.users().messages().get(userId='me', id=msg_id).execute()

        headers = message['payload']['headers']
        subject = next((header['value'] for header in headers if header['name'] == 'Subject'), 'No Subject')

        print(f"Latest email subject: {subject}\n")

    except HttpError as error:
        print(f"An error occurred: {error}")

def create_draft(service, user_id, message_body, original_message):
    """Create and insert a draft email."""
    try:
        original_headers = original_message['payload']['headers']
        subject = next((h['value'] for h in original_headers if h['name'].lower() == 'subject'), '')
        to = next((h['value'] for h in original_headers if h['name'].lower() == 'from'), '')
        original_msg_id = next((h['value'] for h in original_headers if h['name'].lower() == 'message-id'), '')

        message = MIMEText(message_body)
        message['to'] = to
        message['subject'] = f"Re: {subject}"
        message['In-Reply-To'] = original_msg_id
        message['References'] = original_msg_id

        encoded_message = base64.urlsafe_b64encode(message.as_bytes()).decode()
        create_message = {'message': {'raw': encoded_message, 'threadId': original_message['threadId']}}

        draft = service.users().drafts().create(userId=user_id, body=create_message).execute()
        print(f"Draft created successfully. Draft ID: {draft['id']}")
        return draft

    except HttpError as error:
        print(f"An error occurred: {error}")
        return None

def send_email(service, user_id, message):
    """Send an email message."""
    try:
        raw_message = base64.urlsafe_b64encode(message.as_bytes()).decode()
        body = {'raw': raw_message}
        
        sent_message = service.users().messages().send(userId=user_id, body=body).execute()
        print(f"Message sent successfully. Message ID: {sent_message['id']}")
        return sent_message
    except HttpError as error:
        print(f'An error occurred: {error}')
        return None
