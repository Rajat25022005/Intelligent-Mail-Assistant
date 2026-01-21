import datetime
from googleapiclient.discovery import build
from app.services.gmail import get_gmail_service

def check_calendar_availability(service, date_to_check):
    """Checks for busy time slots on a given date."""
    try:
        # Build the calendar service object using the existing credentials
        # Note: service object passed here is typically the gmail service which shares credentials
        calendar_service = build('calendar', 'v3', credentials=service.credentials)

        time_min = date_to_check.isoformat() + "T00:00:00Z" # Start of day in UTC
        time_max = date_to_check.isoformat() + "T23:59:59Z" # End of day in UTC

        print(f"Checking for busy slots on {date_to_check.strftime('%Y-%m-%d')}...")

        freebusy_query = {
            "timeMin": time_min,
            "timeMax": time_max,
            "timeZone": "UTC",
            "items": [{"id": "primary"}]
        }

        results = calendar_service.freebusy().query(body=freebusy_query).execute()
        busy_slots = results['calendars']['primary']['busy']

        if not busy_slots:
            print("-> Calendar is completely free.")
        else:
            print("-> Found busy slots:")
            for slot in busy_slots:
                # Convert '2023-10-27T10:00:00Z' to datetime for formatting if needed, 
                # but API returns ISO strings.
                # Just simple string slicing or parsing can work for display.
                # Assuming ISO format with Z or offset.
                try:
                    start_dt = datetime.datetime.fromisoformat(slot['start'].replace('Z', '+00:00'))
                    end_dt = datetime.datetime.fromisoformat(slot['end'].replace('Z', '+00:00'))
                    print(f"  - Busy from {start_dt.strftime('%I:%M %p')} to {end_dt.strftime('%I:%M %p')}")
                except ValueError:
                     print(f"  - Busy from {slot['start']} to {slot['end']}")


        return busy_slots

    except Exception as e:
        print(f"An error occurred with the Calendar API: {e}")
        return None

if __name__ == "__main__":
    google_service_creds = get_gmail_service()
    if google_service_creds:
        tomorrow = datetime.date.today() + datetime.timedelta(days=1)
        check_calendar_availability(google_service_creds, tomorrow)
