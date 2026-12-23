insert into accounts (id, tenant_id, kind, balance_cents) values
    ('acct_demo_a_merchant', 't_demo_a', 'merchant', 1000000000),
    ('acct_demo_a_recipient', 't_demo_a', 'recipient', 1000000000),
    ('acct_demo_b_merchant', 't_demo_b', 'merchant', 1000000000),
    ('acct_demo_b_recipient', 't_demo_b', 'recipient', 1000000000);

insert into ledger (account_id, ref_type, ref_id, delta, balance_after) values
    ('acct_demo_a_merchant', 'seed', 'demo_accounts', 1000000000, 1000000000),
    ('acct_demo_a_recipient', 'seed', 'demo_accounts', 1000000000, 1000000000),
    ('acct_demo_b_merchant', 'seed', 'demo_accounts', 1000000000, 1000000000),
    ('acct_demo_b_recipient', 'seed', 'demo_accounts', 1000000000, 1000000000);
