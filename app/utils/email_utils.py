import base64

def get_email_body(message):
    """
    Extracts the plain text body from a Gmail message payload.
    """
    if 'parts' in message['payload']:
        parts = message['payload']['parts']
        data = ""
        for part in parts:
            if part.get('mimeType') == 'text/plain' and 'data' in part['body']:
                data = part['body']['data']
                return base64.urlsafe_b64decode(data).decode('utf-8')
    elif 'data' in message['payload']['body']:
        data = message['payload']['body']['data']
        return base64.urlsafe_b64decode(data).decode('utf-8')
    return ""
