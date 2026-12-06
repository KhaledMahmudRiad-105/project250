-- 017: fees. A fee type belongs to a class (tuition, exam fee ...). Billing a
-- class for a month creates one invoice per student; payments reduce the due.
CREATE TABLE fee_types (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    class_id INTEGER NOT NULL REFERENCES classes(id),
    name TEXT NOT NULL,
    amount REAL NOT NULL CHECK (amount > 0),
    UNIQUE (class_id, name)
);

CREATE TABLE invoices (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    student_id INTEGER NOT NULL REFERENCES students(id),
    fee_type_id INTEGER NOT NULL REFERENCES fee_types(id),
    month TEXT NOT NULL,                  -- YYYY-MM
    amount REAL NOT NULL CHECK (amount > 0),
    due_date TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (student_id, fee_type_id, month)   -- never bill twice
);
CREATE INDEX idx_invoices_month ON invoices(month);

CREATE TABLE payments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    invoice_id INTEGER NOT NULL REFERENCES invoices(id),
    amount REAL NOT NULL CHECK (amount > 0),
    paid_on TEXT NOT NULL,
    method TEXT NOT NULL CHECK (method IN ('cash', 'bank', 'bkash', 'nagad', 'card', 'other')),
    reference TEXT,
    received_by INTEGER REFERENCES users(id),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_payments_invoice ON payments(invoice_id);
