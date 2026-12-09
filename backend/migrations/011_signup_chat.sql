-- Sign-up inside the LINE chat (storefront OA): answers are kept here only while the customer is
-- filling them in. The row is deleted when the request is created or cancelled, and ignored after 24 hours.
CREATE TABLE signup_sessions (
  line_user_id     text PRIMARY KEY,
  step             text NOT NULL CHECK (step IN ('package','name','owner_name','email','members','consent')),
  package_id       uuid REFERENCES packages(id),
  name             text NOT NULL DEFAULT '',
  owner_name       text NOT NULL DEFAULT '',
  owner_email      text NOT NULL DEFAULT '',
  expected_members int  NOT NULL DEFAULT 1,
  updated_at       timestamptz NOT NULL DEFAULT now()
);
