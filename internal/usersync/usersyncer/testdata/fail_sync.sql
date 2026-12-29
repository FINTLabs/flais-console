ALTER TABLE user_sync_state ADD CONSTRAINT fail_sync CHECK (developer_count <> 1) NOT VALID;
