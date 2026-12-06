package handlers

import (
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/KhaledMahmudRiad-105/project250/internal/store"
)

var paymentMethods = []string{"cash", "bank", "bkash", "nagad", "card", "other"}

// validMonth checks YYYY-MM.
func validMonth(m string) bool {
	_, err := time.Parse("2006-01", m)
	return err == nil
}

// FeesPage: fee types, billing a class, and finding a student to record a payment.
func (a *App) FeesPage(w http.ResponseWriter, r *http.Request) {
	types, err := a.Store.ListFeeTypes()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	classes, err := a.Store.ClassOptions()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	data := map[string]any{"FeeTypes": types, "Classes": classes,
		"Month": time.Now().Format("2006-01"), "Query": r.URL.Query().Get("q")}
	if q := r.URL.Query().Get("q"); q != "" {
		found, _, err := a.Store.ListStudents(store.StudentFilter{Query: q, PerPage: 20})
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		if id := parseID(q); id != 0 { // also allow typing the student ID
			if st, err := a.Store.GetStudent(id); err == nil {
				found = append([]store.Student{st}, found...)
			}
		}
		data["Found"] = found
	}
	a.render(w, r, http.StatusOK, "fees", View{Title: "Fees", Data: data})
}

func (a *App) FeeTypeCreate(w http.ResponseWriter, r *http.Request) {
	f := store.FeeType{ClassID: formID(r, "class_id"), Name: formText(r, "name")}
	amount, err := strconv.ParseFloat(formText(r, "amount"), 64)
	if err != nil || amount <= 0 || amount > 1e7 || f.Name == "" || len(f.Name) > 60 || f.ClassID == 0 {
		a.redirectError(w, r, "/fees", "Choose a class and enter a name and a positive amount.")
		return
	}
	f.Amount = amount
	id, err := a.Store.CreateFeeType(f)
	switch {
	case store.IsUnique(err):
		a.redirectError(w, r, "/fees", "This class already has a fee with that name.")
	case store.IsForeignKey(err):
		a.redirectError(w, r, "/fees", "Choose an existing class.")
	case err != nil:
		a.serverError(w, r, err)
	default:
		a.audit(r, "create", "fee_type", id, f.Name)
		a.redirect(w, r, "/fees", "Fee type added.")
	}
}

func (a *App) FeeTypeDelete(w http.ResponseWriter, r *http.Request) {
	id := formID(r, "id")
	err := a.Store.DeleteFeeType(id)
	switch {
	case errors.Is(err, store.ErrInUse):
		a.redirectError(w, r, "/fees", "Students were already billed with this fee, so it cannot be deleted.")
	case errors.Is(err, store.ErrNotFound):
		a.notFound(w, r)
	case err != nil:
		a.serverError(w, r, err)
	default:
		a.audit(r, "delete", "fee_type", id, "")
		a.redirect(w, r, "/fees", "Fee type deleted.")
	}
}

// FeeBill bills every student of the fee type's class for a month.
func (a *App) FeeBill(w http.ResponseWriter, r *http.Request) {
	feeTypeID, month, due := formID(r, "fee_type_id"), formText(r, "month"), formText(r, "due_date")
	if feeTypeID == 0 || !validMonth(month) || !validDate(due) {
		a.redirectError(w, r, "/fees", "Choose a fee, a month and a due date.")
		return
	}
	n, err := a.Store.BillClass(feeTypeID, month, due)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "bill", "fee_type", feeTypeID, fmt.Sprintf("%s: %d invoices", month, n))
	if n == 0 {
		a.redirectError(w, r, "/fees", "No new invoices: everyone in the class was already billed for that month.")
		return
	}
	a.redirect(w, r, "/fees", fmt.Sprintf("%d students billed for %s.", n, month))
}

// FeeStudent shows one student's invoices with a payment form.
func (a *App) FeeStudent(w http.ResponseWriter, r *http.Request) {
	st, err := a.Store.GetStudent(queryID(r, "id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	a.renderStudentFees(w, r, st, nil, "fee_student")
}

func (a *App) renderStudentFees(w http.ResponseWriter, r *http.Request, st store.Student, children []store.Child, page string) {
	invoices, err := a.Store.StudentInvoices(st.ID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	payments, err := a.Store.StudentPayments(st.ID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	var total, paid float64
	for _, inv := range invoices {
		total += inv.Amount
		paid += inv.Paid
	}
	a.render(w, r, http.StatusOK, page, View{Title: "Fees", Data: map[string]any{
		"Student": st, "Children": children, "Invoices": invoices, "Payments": payments,
		"Total": total, "Paid": paid, "Due": total - paid, "Methods": paymentMethods, "Today": today(),
	}})
}

func (a *App) FeePay(w http.ResponseWriter, r *http.Request) {
	invoiceID := formID(r, "invoice_id")
	inv, err := a.Store.GetInvoice(invoiceID)
	if err != nil {
		a.notFound(w, r)
		return
	}
	target := "/fees/student?id=" + strconv.FormatInt(inv.StudentID, 10)
	amount, err := strconv.ParseFloat(formText(r, "amount"), 64)
	paidOn, method := formText(r, "paid_on"), r.FormValue("method")
	validMethod := false
	for _, m := range paymentMethods {
		validMethod = validMethod || m == method
	}
	if err != nil || amount <= 0 || !validDate(paidOn) || paidOn > today() || !validMethod {
		a.redirectError(w, r, target, "Enter a positive amount, a payment date (not in the future) and a method.")
		return
	}
	id, err := a.Store.RecordPayment(invoiceID, amount, paidOn, method, formText(r, "reference"), currentUser(r).ID)
	if errors.Is(err, store.ErrOverpay) {
		a.redirectError(w, r, target, fmt.Sprintf("Only %.2f is due on this invoice.", inv.Due()))
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "payment", "invoice", invoiceID, fmt.Sprintf("%.2f %s", amount, method))
	a.redirect(w, r, "/fees/receipt?id="+strconv.FormatInt(id, 10), "Payment recorded.")
}

// FeeReceipt is a printable receipt: admins, or the student / their parents.
func (a *App) FeeReceipt(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	p, err := a.Store.GetPayment(queryID(r, "id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	allowed := u.Role == "admin" || (u.Role == "student" && u.StudentID == p.Invoice.StudentID)
	if u.Role == "parent" {
		allowed, _ = a.Store.ParentHasChild(u.ParentID, p.Invoice.StudentID)
	}
	if !allowed {
		a.notFound(w, r)
		return
	}
	a.render(w, r, http.StatusOK, "receipt", View{Title: "Receipt", Data: p})
}

// Dues: who owes what, by class and month, with CSV export.
func (a *App) DuesReport(w http.ResponseWriter, r *http.Request) {
	classID, month := queryID(r, "class_id"), r.URL.Query().Get("month")
	if month != "" && !validMonth(month) {
		month = ""
	}
	dues, err := a.Store.Dues(classID, month)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if r.URL.Query().Get("format") == "csv" {
		writeCSV(w, "dues.csv", []string{"student", "class", "roll", "fee", "month", "amount", "paid", "due", "due_date"},
			func(out *csv.Writer) {
				for _, i := range dues {
					out.Write([]string{i.StudentName, i.ClassName, i.Roll, i.FeeName, i.Month,
						fmt.Sprintf("%.2f", i.Amount), fmt.Sprintf("%.2f", i.Paid), fmt.Sprintf("%.2f", i.Due()), i.DueDate})
				}
			})
		return
	}
	var total float64
	for _, i := range dues {
		total += i.Due()
	}
	classes, err := a.Store.ClassOptions()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "dues", View{Title: "Dues report", Data: map[string]any{
		"Dues": dues, "Total": total, "Classes": classes, "ClassID": classID, "Month": month,
		"CSVURL": csvURL(r), "Today": today(),
	}})
}

// MyFees: a student's (or a parent's child's) invoices and receipts.
func (a *App) MyFees(w http.ResponseWriter, r *http.Request) {
	st, children, ok := a.myStudent(w, r)
	if !ok {
		return
	}
	a.renderStudentFees(w, r, st, children, "my_fees")
}
