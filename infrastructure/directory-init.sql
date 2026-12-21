\getenv app_password DIRECTORY_PASSWORD
CREATE ROLE directory LOGIN PASSWORD :'app_password';
REVOKE ALL ON DATABASE weremote FROM PUBLIC;
GRANT CONNECT ON DATABASE weremote TO directory;
GRANT USAGE, CREATE ON SCHEMA public TO directory;
