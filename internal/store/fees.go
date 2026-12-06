package store

import (
	"database/sql"
	"errors"
)

// ErrOverpay means a payment is larger than what is still due.
var ErrOverpay = errors.New("payment is more than the amount due")

type FeeType struct {
	ID        int64
	ClassID   int64
	ClassName string
	Name      string
	Amount    float64
}

func (s *Store) ListFeeTypes() ([]FeeType, error) {
	rows, err := s.DB.Query(`
		SELECT f.id, f.class_id, c.name, f.name, f.amount
		FROM fee_types f JOIN classes c ON c.id = f.class_id
		ORDER BY c.id, f.name`)
	return collect(rows, err, func(r scanner) (FeeType, error) {
		var f FeeType
		err := r.Scan(&f.ID, &f.ClassID, &f.ClassName, &f.Name, &f.Amount)
		return f, err
	})
}

func (s *Store) CreateFeeType(f FeeType) (int64, error) {
	res, err := s.DB.Exec("INSERT INTO fee_types (class_id, name, amount) VALUES (?, ?, ?)",
		f.ClassID, f.Name, f.Amount)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// DeleteFeeType refuses once students were billed with it.
func (s *Store) DeleteFeeType(id int64) error {
	used, err := s.exists("SELECT COUNT(*) FROM invoices WHERE fee_type_id = ?", id)
	if err != nil {
		return err
	}
	if used {
		return ErrInUse
	}
	return checkAffected(s.DB.Exec("DELETE FROM fee_types WHERE id = ?", id))
}

// BillClass creates one invoice per student of the fee type's class for a
// month. Students already billed for that fee and month are skipped.
func (s *Store) BillClass(feeTypeID int64, month, dueDate string) (int, error) {
	res, err := s.DB.Exec(`
		INSERT INTO invoices (student_id, fee_type_id, month, amount, due_date)
		SELECT st.id, f.id, ?, f.amount, ? FROM fee_types f
		JOIN students st ON st.class_id = f.class_id
		WHERE f.id = ?
		ON CONFLICT (student_id, fee_type_id, month) DO NOTHING`, month, dueDate, feeTypeID)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

type Invoice struct {
	ID          int64
	StudentID   int64
	StudentName string
	ClassName   string
	Roll        string
	FeeName     string
	Month       string
	Amount      float64
	Paid        float64
	DueDate     string
}

// Due is what is still to be paid.
func (i Invoice) Due() float64 { return i.Amount - i.Paid }

const invoiceSelect = `
	SELECT i.id, st.id, st.name, c.name, st.roll_number, f.name, i.month, i.amount,
	       COALESCE((SELECT SUM(p.amount) FROM payments p WHERE p.invoice_id = i.id), 0),
	       i.due_date
	FROM invoices i
	JOIN students st ON st.id = i.student_id
	JOIN classes c ON c.id = st.class_id
	JOIN fee_types f ON f.id = i.fee_type_id`

func scanInvoice(r scanner) (Invoice, error) {
	var i Invoice
	err := r.Scan(&i.ID, &i.StudentID, &i.StudentName, &i.ClassName, &i.Roll, &i.FeeName,
		&i.Month, &i.Amount, &i.Paid, &i.DueDate)
	return i, err
}

func (s *Store) StudentInvoices(studentID int64) ([]Invoice, error) {
	rows, err := s.DB.Query(invoiceSelect+" WHERE i.student_id = ? ORDER BY i.month DESC, f.name", studentID)
	return collect(rows, err, scanInvoice)
}

func (s *Store) GetInvoice(id int64) (Invoice, error) {
	i, err := scanInvoice(s.DB.QueryRow(invoiceSelect+" WHERE i.id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return i, ErrNotFound
	}
	return i, err
}

// Dues lists invoices that are not fully paid (filter by class and/or month).
func (s *Store) Dues(classID int64, month string) ([]Invoice, error) {
	rows, err := s.DB.Query(invoiceSelect+`
		WHERE (? = 0 OR st.class_id = ?) AND (? = '' OR i.month = ?)
		  AND i.amount > COALESCE((SELECT SUM(p.amount) FROM payments p WHERE p.invoice_id = i.id), 0)
		ORDER BY c.id, CAST(st.roll_number AS INTEGER), i.month`, classID, classID, month, month)
	return collect(rows, err, scanInvoice)
}

// UnpaidTotal is the sum still owed by everyone (for the dashboard).
func (s *Store) UnpaidTotal() (float64, error) {
	var total float64
	err := s.DB.QueryRow(`
		SELECT COALESCE(SUM(i.amount - COALESCE((SELECT SUM(p.amount) FROM payments p WHERE p.invoice_id = i.id), 0)), 0)
		FROM invoices i`).Scan(&total)
	return total, err
}

type Payment struct {
	ID         int64
	Invoice    Invoice
	Amount     float64
	PaidOn     string
	Method     string
	Reference  string
	ReceivedBy string
}

// RecordPayment checks the amount against what is due inside one transaction.
func (s *Store) RecordPayment(invoiceID int64, amount float64, paidOn, method, reference string, userID int64) (int64, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var due float64
	err = tx.QueryRow(`
		SELECT i.amount - COALESCE((SELECT SUM(p.amount) FROM payments p WHERE p.invoice_id = i.id), 0)
		FROM invoices i WHERE i.id = ?`, invoiceID).Scan(&due)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if amount > due+0.001 {
		return 0, ErrOverpay
	}
	res, err := tx.Exec(`
		INSERT INTO payments (invoice_id, amount, paid_on, method, reference, received_by)
		VALUES (?, ?, ?, ?, ?, ?)`, invoiceID, amount, paidOn, method, nullStr(reference), nullInt(userID))
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

func (s *Store) GetPayment(id int64) (Payment, error) {
	var p Payment
	var invoiceID int64
	err := s.DB.QueryRow(`
		SELECT p.id, p.invoice_id, p.amount, p.paid_on, p.method, COALESCE(p.reference, ''),
		       COALESCE(u.username, '')
		FROM payments p LEFT JOIN users u ON u.id = p.received_by
		WHERE p.id = ?`, id).Scan(&p.ID, &invoiceID, &p.Amount, &p.PaidOn, &p.Method, &p.Reference, &p.ReceivedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	if err != nil {
		return p, err
	}
	p.Invoice, err = s.GetInvoice(invoiceID)
	return p, err
}

// StudentPayments lists every payment of a student (newest first).
func (s *Store) StudentPayments(studentID int64) ([]Payment, error) {
	rows, err := s.DB.Query(`
		SELECT p.id, p.amount, p.paid_on, p.method, COALESCE(p.reference, ''), f.name, i.month
		FROM payments p JOIN invoices i ON i.id = p.invoice_id JOIN fee_types f ON f.id = i.fee_type_id
		WHERE i.student_id = ? ORDER BY p.paid_on DESC, p.id DESC`, studentID)
	return collect(rows, err, func(r scanner) (Payment, error) {
		var p Payment
		err := r.Scan(&p.ID, &p.Amount, &p.PaidOn, &p.Method, &p.Reference, &p.Invoice.FeeName, &p.Invoice.Month)
		return p, err
	})
}
