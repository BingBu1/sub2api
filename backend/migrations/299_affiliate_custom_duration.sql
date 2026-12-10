-- NULL inherits the global duration; zero is unlimited.
ALTER TABLE user_affiliates
ADD COLUMN IF NOT EXISTS aff_rebate_duration_days INTEGER
CHECK (aff_rebate_duration_days >= 0 AND aff_rebate_duration_days <= 3650);
