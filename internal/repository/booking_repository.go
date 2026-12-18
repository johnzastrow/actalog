package repository

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/johnzastrow/actalog/internal/domain"
)

// BookingRepository implements domain.BookingRepository
type BookingRepository struct {
	db *sql.DB
}

// NewBookingRepository creates a new booking repository
func NewBookingRepository(db *sql.DB) *BookingRepository {
	return &BookingRepository{db: db}
}

// bookingTx is a transaction that holds the lock on one class
type bookingTx struct {
	*sql.Tx
	now      time.Time
	id       int64
	orgID    int64
	name     string
	start    time.Time
	capacity int
	status   string
}

const activeStatuses = `('reserved', 'checked_in', 'attended')`

// inSession locks the class, runs fn and commits. Any error undoes everything.
func (r *BookingRepository) inSession(sessionID int64, fn func(*bookingTx) error) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin booking: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // does nothing after a commit

	b := &bookingTx{Tx: tx, now: time.Now().UTC()}
	if err := b.lock(sessionID); err != nil {
		return err
	}
	if err := fn(b); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit booking: %w", err)
	}
	return nil
}

func (b *bookingTx) exec(query string, args ...any) (int64, error) {
	result, err := b.Exec(rebindQuery(query), args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// insert runs an INSERT and returns the new ID
func (b *bookingTx) insert(query string, args ...any) (int64, error) {
	var id int64
	if currentDriver == "postgres" {
		err := b.QueryRow(rebindQuery(query)+" RETURNING id", args...).Scan(&id)
		return id, err
	}
	result, err := b.Exec(query, args...)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// ids runs a query that selects one ID column. It reads all rows before returning,
// because a transaction cannot run another statement while rows are open.
func (b *bookingTx) ids(query string, args ...any) ([]int64, error) {
	rows, err := b.Query(rebindQuery(query), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() // rows.Err reports read errors
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// lock makes other bookings of the class wait until this transaction ends. An UPDATE
// that changes nothing takes the lock on all three databases; SELECT ... FOR UPDATE
// does not exist in SQLite. It must be the first statement: what is read before the
// lock is held could be out of date.
func (b *bookingTx) lock(sessionID int64) error {
	if _, err := b.exec(`UPDATE class_sessions SET updated_at = updated_at WHERE id = ?`, sessionID); err != nil {
		return fmt.Errorf("failed to lock class session: %w", err)
	}
	b.id = sessionID
	err := b.QueryRow(rebindQuery(`SELECT organization_id, name, start_time, capacity, status
		FROM class_sessions WHERE id = ?`), sessionID).Scan(&b.orgID, &b.name, &b.start, &b.capacity, &b.status)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrClassSessionNotFound
	}
	if err != nil {
		return fmt.Errorf("failed to read class session: %w", err)
	}
	return nil
}

func (b *bookingTx) upcoming() bool {
	return b.status == domain.SessionStatusScheduled && b.start.After(b.now)
}

func (b *bookingTx) freePlaces() (int, error) {
	var taken int
	err := b.QueryRow(rebindQuery(`SELECT COUNT(*) FROM reservations WHERE session_id = ? AND status IN `+activeStatuses), b.id).Scan(&taken)
	if err != nil {
		return 0, fmt.Errorf("failed to count reservations: %w", err)
	}
	return b.capacity - taken, nil
}

// reservation returns the ID and status of the user's reservation, or a zero ID
func (b *bookingTx) reservation(userID int64) (id int64, status string, err error) {
	err = b.QueryRow(rebindQuery(`SELECT id, status FROM reservations WHERE session_id = ? AND user_id = ?`), b.id, userID).Scan(&id, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", nil
	}
	if err != nil {
		return 0, "", fmt.Errorf("failed to read reservation: %w", err)
	}
	return id, status, nil
}

// reserve writes the reservation and spends a credit. The caller has checked that
// there is a place.
func (b *bookingTx) reserve(userID int64) (*domain.Reservation, error) {
	id, status, err := b.reservation(userID)
	if err != nil {
		return nil, err
	}
	if id != 0 && status != domain.ReservationStatusCancelled {
		return nil, domain.ErrAlreadyReserved
	}
	creditID, err := b.spendCredit(userID)
	if err != nil {
		return nil, err
	}
	// Each member has one reservation per class, so a cancelled one is used again
	if id != 0 {
		_, err = b.exec(`UPDATE reservations SET status = ?, reserved_at = ?, credit_id = ?, cancelled_at = NULL,
			cancelled_reason = NULL, checked_in_at = NULL, checked_in_by_user_id = NULL, updated_at = ? WHERE id = ?`,
			domain.ReservationStatusReserved, b.now, creditID, b.now, id)
	} else {
		id, err = b.insert(`INSERT INTO reservations (session_id, user_id, status, reserved_at, credit_id, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, b.id, userID, domain.ReservationStatusReserved, b.now, creditID, b.now, b.now)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to save reservation: %w", err)
	}
	// A place in the class ends the wait
	if _, err := b.exec(`UPDATE waitlist_entries SET status = ?, promoted_at = ?, updated_at = ?
		WHERE session_id = ? AND user_id = ? AND status = ?`,
		domain.WaitlistStatusPromoted, b.now, b.now, b.id, userID, domain.WaitlistStatusWaiting); err != nil {
		return nil, fmt.Errorf("failed to update waitlist entry: %w", err)
	}
	return &domain.Reservation{ID: id, SessionID: b.id, UserID: userID, Status: domain.ReservationStatusReserved,
		ReservedAt: b.now, CreatedAt: b.now, UpdatedAt: b.now}, nil
}

// spendCredit takes one credit, from the balance that expires first, and returns the
// ID of that balance. It returns nil if the member has no credit.
func (b *bookingTx) spendCredit(userID int64) (*int64, error) {
	balances, err := b.ids(`SELECT id FROM user_class_credits
		WHERE user_id = ? AND organization_id = ? AND credits_used < credits_total AND (expires_at IS NULL OR expires_at > ?)
		ORDER BY CASE WHEN expires_at IS NULL THEN 1 ELSE 0 END, expires_at, purchased_at, id`, userID, b.orgID, b.now)
	if err != nil {
		return nil, fmt.Errorf("failed to read credits: %w", err)
	}
	for _, id := range balances {
		// The class is locked but the balance is not: a booking of another class may
		// have just spent the last credit, so the condition is checked again here
		n, err := b.exec(`UPDATE user_class_credits SET credits_used = credits_used + 1, updated_at = ?
			WHERE id = ? AND credits_used < credits_total`, b.now, id)
		if err != nil {
			return nil, fmt.Errorf("failed to spend credit: %w", err)
		}
		if n == 1 {
			return &id, nil
		}
	}
	return nil, nil
}

// refund gives back the credit that a reservation spent, if it spent one
func (b *bookingTx) refund(reservationID int64) (bool, error) {
	n, err := b.exec(`UPDATE user_class_credits SET credits_used = credits_used - 1, updated_at = ?
		WHERE credits_used > 0 AND id = (SELECT credit_id FROM reservations WHERE id = ?)`, b.now, reservationID)
	if err != nil {
		return false, fmt.Errorf("failed to give credit back: %w", err)
	}
	if _, err := b.exec(`UPDATE reservations SET credit_id = NULL WHERE id = ?`, reservationID); err != nil {
		return false, fmt.Errorf("failed to clear credit of reservation: %w", err)
	}
	return n > 0, nil
}

// notify puts a message on the member's Notifications page. The page adds the time of
// the class, because only the browser knows the member's time zone.
func (b *bookingTx) notify(userID int64, kind, title, message string) error {
	data, err := json.Marshal(map[string]any{"session_id": b.id, "start_time": b.start.UTC().Format(time.RFC3339)})
	if err != nil {
		return err
	}
	if _, err := b.exec(`INSERT INTO notifications (user_id, organization_id, type, title, message, data, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, userID, b.orgID, kind, title, message, string(data), b.now, b.now); err != nil {
		return fmt.Errorf("failed to create notification: %w", err)
	}
	return nil
}

func (b *bookingTx) notifyCancelled(userID int64, reason string) error {
	message := fmt.Sprintf("%s was cancelled.", b.name)
	if reason != "" {
		message += " Reason: " + reason
	}
	return b.notify(userID, domain.NotificationTypeClassCancelled, "Class cancelled", message)
}

// fill gives free places to waiting members until the class is full
func (b *bookingTx) fill() ([]*domain.Reservation, error) {
	if !b.upcoming() {
		return nil, nil
	}
	free, err := b.freePlaces()
	if err != nil || free <= 0 {
		return nil, err
	}
	waiting, err := b.ids(`SELECT we.user_id FROM waitlist_entries we JOIN users u ON u.id = we.user_id
		WHERE we.session_id = ? AND we.status = ? AND u.account_disabled = ? ORDER BY we.position, we.id`,
		b.id, domain.WaitlistStatusWaiting, false)
	if err != nil {
		return nil, fmt.Errorf("failed to read waitlist: %w", err)
	}
	var promoted []*domain.Reservation
	for _, userID := range waiting {
		if len(promoted) == free {
			break
		}
		reservation, err := b.reserve(userID)
		if errors.Is(err, domain.ErrAlreadyReserved) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if err := b.notify(userID, domain.NotificationTypeWaitlistPromotion, "You have a place",
			fmt.Sprintf("A place opened up in %s and it is now yours. If you cannot come, please cancel your reservation.", b.name)); err != nil {
			return nil, err
		}
		promoted = append(promoted, reservation)
	}
	return promoted, b.renumber()
}

// renumber closes gaps in the waitlist
func (b *bookingTx) renumber() error {
	waiting, err := b.ids(`SELECT id FROM waitlist_entries WHERE session_id = ? AND status = ? ORDER BY position, id`,
		b.id, domain.WaitlistStatusWaiting)
	if err != nil {
		return fmt.Errorf("failed to read waitlist: %w", err)
	}
	for i, id := range waiting {
		if _, err := b.exec(`UPDATE waitlist_entries SET position = ?, updated_at = ? WHERE id = ? AND position <> ?`,
			i+1, b.now, id, i+1); err != nil {
			return fmt.Errorf("failed to renumber waitlist: %w", err)
		}
	}
	return nil
}

// Book gives the user a place in the class
func (r *BookingRepository) Book(sessionID, userID int64) (reservation *domain.Reservation, err error) {
	err = r.inSession(sessionID, func(b *bookingTx) error {
		if b.status != domain.SessionStatusScheduled {
			return domain.ErrSessionNotActive
		}
		id, status, err := b.reservation(userID)
		if err != nil {
			return err
		}
		if id != 0 && status != domain.ReservationStatusCancelled {
			return domain.ErrAlreadyReserved
		}
		free, err := b.freePlaces()
		if err != nil {
			return err
		}
		if free <= 0 {
			return domain.ErrSessionFull
		}
		if reservation, err = b.reserve(userID); err != nil {
			return err
		}
		return b.renumber()
	})
	if err != nil {
		return nil, err
	}
	return reservation, nil
}

// CancelBooking frees the user's place and gives it to the next in line. The credit
// comes back only before the class starts and only if the member was not checked in.
func (r *BookingRepository) CancelBooking(sessionID, userID int64, reason string) (promoted []*domain.Reservation, err error) {
	err = r.inSession(sessionID, func(b *bookingTx) error {
		id, status, err := b.reservation(userID)
		if err != nil {
			return err
		}
		if id == 0 {
			return domain.ErrReservationNotFound
		}
		if status != domain.ReservationStatusReserved && status != domain.ReservationStatusCheckedIn {
			return domain.ErrCannotCancelReservation
		}
		if status == domain.ReservationStatusReserved && b.start.After(b.now) {
			if _, err := b.refund(id); err != nil {
				return err
			}
		}
		if err := b.cancelReservation(id, reason); err != nil {
			return err
		}
		promoted, err = b.fill()
		return err
	})
	if errors.Is(err, domain.ErrClassSessionNotFound) {
		err = domain.ErrReservationNotFound
	}
	if err != nil {
		return nil, err
	}
	return promoted, nil
}

func (b *bookingTx) cancelReservation(id int64, reason string) error {
	if _, err := b.exec(`UPDATE reservations SET status = ?, cancelled_at = ?, cancelled_reason = ?, updated_at = ? WHERE id = ?`,
		domain.ReservationStatusCancelled, b.now, reason, b.now, id); err != nil {
		return fmt.Errorf("failed to cancel reservation: %w", err)
	}
	return nil
}

// FillFromWaitlist gives free places to waiting members
func (r *BookingRepository) FillFromWaitlist(sessionID int64) (promoted []*domain.Reservation, err error) {
	err = r.inSession(sessionID, func(b *bookingTx) error {
		promoted, err = b.fill()
		return err
	})
	if err != nil {
		return nil, err
	}
	return promoted, nil
}

type bookedMember struct {
	reservationID, userID int64
	status                string
}

// booked lists the members with a place, by user ID: transactions that lock credit
// balances in the same order do not block each other
func (b *bookingTx) booked() ([]bookedMember, error) {
	rows, err := b.Query(rebindQuery(`SELECT id, user_id, status FROM reservations
		WHERE session_id = ? AND status IN `+activeStatuses+` ORDER BY user_id`), b.id)
	if err != nil {
		return nil, fmt.Errorf("failed to read reservations: %w", err)
	}
	defer func() { _ = rows.Close() }() // rows.Err reports read errors
	var members []bookedMember
	for rows.Next() {
		var m bookedMember
		if err := rows.Scan(&m.reservationID, &m.userID, &m.status); err != nil {
			return nil, fmt.Errorf("failed to read reservation: %w", err)
		}
		members = append(members, m)
	}
	return members, rows.Err()
}

// CancelSession cancels the class with its bookings and waitlist
func (r *BookingRepository) CancelSession(sessionID int64, reason string) (notified int, err error) {
	err = r.inSession(sessionID, func(b *bookingTx) error {
		if b.status != domain.SessionStatusScheduled && b.status != domain.SessionStatusInProgress {
			return domain.ErrSessionNotActive
		}
		if _, err := b.exec(`UPDATE class_sessions SET status = ?, cancelled_at = ?, cancelled_reason = ?, updated_at = ? WHERE id = ?`,
			domain.SessionStatusCancelled, b.now, reason, b.now, b.id); err != nil {
			return fmt.Errorf("failed to cancel class session: %w", err)
		}
		members, err := b.booked()
		if err != nil {
			return err
		}
		affected := make([]int64, 0, len(members))
		for _, m := range members {
			// The class does not take place, so members who checked in get theirs back too
			if _, err := b.refund(m.reservationID); err != nil {
				return err
			}
			if err := b.cancelReservation(m.reservationID, reason); err != nil {
				return err
			}
			affected = append(affected, m.userID)
		}
		waiting, err := b.ids(`SELECT user_id FROM waitlist_entries WHERE session_id = ? AND status = ?`, b.id, domain.WaitlistStatusWaiting)
		if err != nil {
			return fmt.Errorf("failed to read waitlist: %w", err)
		}
		if _, err := b.exec(`UPDATE waitlist_entries SET status = ?, updated_at = ? WHERE session_id = ? AND status = ?`,
			domain.WaitlistStatusCancelled, b.now, b.id, domain.WaitlistStatusWaiting); err != nil {
			return fmt.Errorf("failed to close waitlist: %w", err)
		}
		affected = append(affected, waiting...)
		for _, userID := range affected {
			if err := b.notifyCancelled(userID, reason); err != nil {
				return err
			}
		}
		notified = len(affected)
		return nil
	})
	if err != nil {
		return 0, err
	}
	return notified, nil
}

// ReleaseSessions prepares classes for deletion
func (r *BookingRepository) ReleaseSessions(sessionIDs []int64) (notified, refunded int, err error) {
	for _, sessionID := range sessionIDs {
		told, returned := 0, 0
		err := r.inSession(sessionID, func(b *bookingTx) error {
			members, err := b.booked()
			if err != nil {
				return err
			}
			for _, m := range members {
				if m.status == domain.ReservationStatusReserved {
					ok, err := b.refund(m.reservationID)
					if err != nil {
						return err
					}
					if ok {
						returned++
					}
				}
				if b.upcoming() {
					if err := b.notifyCancelled(m.userID, ""); err != nil {
						return err
					}
					told++
				}
			}
			return nil
		})
		if errors.Is(err, domain.ErrClassSessionNotFound) {
			continue // deleted in the meantime
		}
		if err != nil {
			return notified, refunded, err
		}
		notified, refunded = notified+told, refunded+returned
	}
	return notified, refunded, nil
}

// JoinWaitlist puts the user at the end of the line for a full class
func (r *BookingRepository) JoinWaitlist(sessionID, userID int64) (entry *domain.WaitlistEntry, err error) {
	err = r.inSession(sessionID, func(b *bookingTx) error {
		if !b.upcoming() {
			return domain.ErrSessionNotActive
		}
		reservationID, status, err := b.reservation(userID)
		if err != nil {
			return err
		}
		if reservationID != 0 && status != domain.ReservationStatusCancelled {
			return domain.ErrAlreadyReserved
		}
		var id int64
		err = b.QueryRow(rebindQuery(`SELECT id, status FROM waitlist_entries WHERE session_id = ? AND user_id = ?`), b.id, userID).Scan(&id, &status)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("failed to read waitlist entry: %w", err)
		}
		if id != 0 && status == domain.WaitlistStatusWaiting {
			return domain.ErrAlreadyOnWaitlist
		}
		free, err := b.freePlaces()
		if err != nil {
			return err
		}
		if free > 0 {
			return domain.ErrSessionHasPlaces
		}
		var last int
		if err := b.QueryRow(rebindQuery(`SELECT COALESCE(MAX(position), 0) FROM waitlist_entries WHERE session_id = ? AND status = ?`),
			b.id, domain.WaitlistStatusWaiting).Scan(&last); err != nil {
			return fmt.Errorf("failed to read waitlist: %w", err)
		}
		// Each member has one entry per class, so the entry of someone who left is used again
		if id != 0 {
			_, err = b.exec(`UPDATE waitlist_entries SET status = ?, position = ?, joined_at = ?, promoted_at = NULL,
				expired_at = NULL, updated_at = ? WHERE id = ?`, domain.WaitlistStatusWaiting, last+1, b.now, b.now, id)
		} else {
			id, err = b.insert(`INSERT INTO waitlist_entries (session_id, user_id, position, status, joined_at, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?)`, b.id, userID, last+1, domain.WaitlistStatusWaiting, b.now, b.now, b.now)
		}
		if err != nil {
			return fmt.Errorf("failed to save waitlist entry: %w", err)
		}
		entry = &domain.WaitlistEntry{ID: id, SessionID: b.id, UserID: userID, Position: last + 1,
			Status: domain.WaitlistStatusWaiting, JoinedAt: b.now, CreatedAt: b.now, UpdatedAt: b.now}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return entry, nil
}

// LeaveWaitlist takes the user out of the line
func (r *BookingRepository) LeaveWaitlist(sessionID, userID int64) error {
	err := r.inSession(sessionID, func(b *bookingTx) error {
		n, err := b.exec(`UPDATE waitlist_entries SET status = ?, updated_at = ? WHERE session_id = ? AND user_id = ? AND status = ?`,
			domain.WaitlistStatusCancelled, b.now, b.id, userID, domain.WaitlistStatusWaiting)
		if err != nil {
			return fmt.Errorf("failed to leave waitlist: %w", err)
		}
		if n == 0 {
			return domain.ErrWaitlistEntryNotFound
		}
		return b.renumber()
	})
	if errors.Is(err, domain.ErrClassSessionNotFound) {
		return domain.ErrWaitlistEntryNotFound
	}
	return err
}
