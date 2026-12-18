package domain

import "errors"

// Reasons why a booking or waitlist request is refused
var (
	ErrClassSessionNotFound    = errors.New("class session not found")
	ErrSessionNotActive        = errors.New("session is not in an active state")
	ErrSessionFull             = errors.New("session is full")
	ErrSessionHasPlaces        = errors.New("session still has places")
	ErrAlreadyReserved         = errors.New("user already has a reservation for this session")
	ErrReservationNotFound     = errors.New("reservation not found")
	ErrCannotCancelReservation = errors.New("cannot cancel this reservation")
	ErrAlreadyOnWaitlist       = errors.New("user is already on the waitlist")
	ErrWaitlistEntryNotFound   = errors.New("waitlist entry not found")
)

// BookingRepository changes who has a place in a class. Places, the waitlist and
// class credits depend on each other, so each method is one transaction that first
// locks the class: simultaneous requests for a class take effect one after another.
//
// Booking spends one class credit if the member has one; the reservation records
// which, so that only a credit that was spent is ever given back.
type BookingRepository interface {
	// Book gives the user a place
	Book(sessionID, userID int64) (*Reservation, error)
	// CancelBooking frees the user's place and gives it to the next in line. It
	// returns the members who moved up from the waitlist.
	CancelBooking(sessionID, userID int64, reason string) ([]*Reservation, error)
	// FillFromWaitlist gives free places to waiting members, in order
	FillFromWaitlist(sessionID int64) ([]*Reservation, error)
	// CancelSession cancels the class with its bookings and waitlist, gives credits
	// back and notifies everyone affected. It returns how many were notified.
	CancelSession(sessionID int64, reason string) (int, error)
	// ReleaseSessions prepares classes for deletion: it gives back the credits of
	// members who were not checked in and notifies those booked in upcoming classes.
	ReleaseSessions(sessionIDs []int64) (notified, refunded int, err error)
	JoinWaitlist(sessionID, userID int64) (*WaitlistEntry, error)
	LeaveWaitlist(sessionID, userID int64) error
}
