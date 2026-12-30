-- Team alerts to LINE groups: staff make a short-lived code in the web, then type it in a group
-- that has the storefront OA, which links that group to receive alerts.
CREATE TABLE IF NOT EXISTS team_notify_codes (
  code       text PRIMARY KEY,
  expires_at timestamptz NOT NULL
);
CREATE TABLE IF NOT EXISTS team_notify_groups (
  group_id   text PRIMARY KEY,
  created_at timestamptz NOT NULL DEFAULT now()
);
