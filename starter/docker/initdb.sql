-- PostgreSQL runs this once, when its volume is new: the tests get a database
-- of their own, so they never meet the rows make run created.
CREATE DATABASE app_test OWNER app;
