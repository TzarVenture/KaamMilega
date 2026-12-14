package instant_work

import (
	"context"
	"fmt"
	"html"
	"log"
	"time"

	"km-backend/internal/common/money"
	"km-backend/internal/features/notification"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Bill emails: once a booking is paid, the hirer gets their bill and the worker their earnings
// receipt, each as the same PDF as "Download bill". A wallet booking counts as paid when the
// wallet pays the worker; a cash booking when the worker says the cash came. Each side is emailed
// once (hirer_bill_emailed_at / worker_bill_emailed_at), only to a verified email, and always in
// the background: email can never slow down or undo a payment.

// billMailer is the part of the mailer bill emails use
type billMailer interface {
	SendWithAttachments(to, subject, htmlBody string, files []notification.Attachment) error
}

// billEmailRepository marks each side's bill email as sent, once
type billEmailRepository interface {
	// ClaimBillEmail marks the side's bill as emailed; false if it already was
	ClaimBillEmail(ctx context.Context, jobID primitive.ObjectID, side receiptSide) (bool, error)
	// ReleaseBillEmail clears the mark after a failed send, so the next trigger tries again
	ReleaseBillEmail(ctx context.Context, jobID primitive.ObjectID, side receiptSide) error
}

// billEmailTimeout bounds one background bill email (the PDF, the lookups and the send)
const billEmailTimeout = 5 * time.Minute

// billRetryWaits are the waits before each new try of a failed bill email (tests shorten them)
var billRetryWaits = []time.Duration{30 * time.Second, 2 * time.Minute}

// billPaid: the money for the booking has really been paid. Cash is paid once the worker
// confirms it, not when the kaam ends.
func billPaid(job *InstantJob) bool {
	if job == nil || job.AmountPaise <= 0 || job.CandidateID == nil || !receiptReady(job) {
		return false
	}
	return job.PaymentMethod != PaymentCash || job.CashStatus == CashReceived
}

// emailBills emails both sides their bill in the background, if the booking is paid
func (s *InstantWorkServiceImpl) emailBills(job *InstantJob) {
	mailer, ok := s.mailer.(billMailer)
	if !ok || !notification.CanDeliver(s.mailer) || !billPaid(job) {
		return
	}
	j := *job // its own copy: the caller keeps using job
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), billEmailTimeout)
		defer cancel()
		s.emailBill(ctx, mailer, &j, receiptHirer, j.RecruiterID)
		s.emailBill(ctx, mailer, &j, receiptWorker, *j.CandidateID)
	}()
}

// emailBill sends one side's bill, once, to their verified email
func (s *InstantWorkServiceImpl) emailBill(ctx context.Context, mailer billMailer, job *InstantJob, side receiptSide, userID primitive.ObjectID) {
	if s.userRepo == nil {
		return
	}
	u, err := s.userRepo.FindUserByID(ctx, userID.Hex())
	if err != nil || u == nil || u.Email == "" || !u.IsEmailVerified {
		return
	}
	claimed, err := s.repo.ClaimBillEmail(ctx, job.ID, side)
	if err != nil || !claimed {
		if err != nil {
			log.Printf("[instant] bill email %s: %v", job.ID.Hex(), err)
		}
		return
	}
	subject, body := s.billEmailText(ctx, job, side, u.Name)
	f, err := s.receiptFile(ctx, job, side)
	if err == nil {
		files := []notification.Attachment{{Name: f.Name, ContentType: "application/pdf", Data: f.PDF}}
		// A short mail outage shouldn't lose the bill: try again after each wait
		for _, wait := range append([]time.Duration{0}, billRetryWaits...) {
			if wait > 0 {
				log.Printf("[instant] bill email %s: %v; trying again in %v", job.ID.Hex(), err, wait)
				time.Sleep(wait)
			}
			if err = mailer.SendWithAttachments(u.Email, subject, body, files); err == nil {
				break
			}
		}
	}
	if err != nil { // given up: clear the mark so the bill isn't recorded as sent
		log.Printf("[instant] bill email %s: %v", job.ID.Hex(), err)
		if err := s.repo.ReleaseBillEmail(context.Background(), job.ID, side); err != nil {
			log.Printf("[instant] bill email %s: release: %v", job.ID.Hex(), err)
		}
	}
}

// billEmailText is the subject and the short HTML note that goes with the PDF
func (s *InstantWorkServiceImpl) billEmailText(ctx context.Context, job *InstantJob, side receiptSide, name string) (subject, body string) {
	service := s.skillLabel(ctx, job.Skill)
	number := receiptNumber(job.ID)
	amount := money.INR(job.AmountPaise)
	greeting := "Hi"
	if n := firstName(name); n != "" {
		greeting = "Hi " + n
	}
	support := html.EscapeString(s.cfg.Support())
	foot := fmt.Sprintf(`<p>Questions? Reply to this email or write to <a href="mailto:%s">%s</a> with the receipt number.</p>
<p>Kaam Milega</p>`, support, support)
	if side == receiptWorker {
		subject = fmt.Sprintf("Your Kaam Milega earnings receipt %s: %s", number, amount)
		body = fmt.Sprintf(`<p>%s,</p>
<p>Thank you for your %s kaam. You earned <strong>%s</strong>. Your earnings receipt <strong>%s</strong> is attached as a PDF.</p>`,
			html.EscapeString(greeting), html.EscapeString(service), amount, number) + foot
		return subject, body
	}
	subject = fmt.Sprintf("Your Kaam Milega bill %s: %s", number, amount)
	body = fmt.Sprintf(`<p>%s,</p>
<p>Thank you for your %s booking. You paid <strong>%s</strong>. Your bill <strong>%s</strong> is attached as a PDF.</p>`,
		html.EscapeString(greeting), html.EscapeString(service), amount, number) + foot
	return subject, body
}

// billColumn is the sent mark for a side
func billColumn(side receiptSide) string {
	if side == receiptWorker {
		return "worker_bill_emailed_at"
	}
	return "hirer_bill_emailed_at"
}

func (r *InstantWorkRepositoryImpl) ClaimBillEmail(ctx context.Context, jobID primitive.ObjectID, side receiptSide) (bool, error) {
	col := billColumn(side)
	res := r.conn(ctx).Exec(`UPDATE instant_jobs SET `+col+` = now() WHERE id = ? AND `+col+` IS NULL`, jobID.Hex())
	return res.RowsAffected > 0, res.Error
}

func (r *InstantWorkRepositoryImpl) ReleaseBillEmail(ctx context.Context, jobID primitive.ObjectID, side receiptSide) error {
	return r.conn(ctx).Exec(`UPDATE instant_jobs SET `+billColumn(side)+` = NULL WHERE id = ?`, jobID.Hex()).Error
}
