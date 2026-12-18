package service

import (
	"testing"

	"github.com/johnzastrow/actalog/internal/domain"
)

// oneReservationRepo holds a single reservation; other methods are not used.
type oneReservationRepo struct {
	domain.ReservationRepository
	reservation domain.Reservation
}

func (r oneReservationRepo) GetByID(id int64) (*domain.Reservation, error) {
	if id != r.reservation.ID {
		return nil, nil
	}
	return &r.reservation, nil
}

func TestVerifyReservationInSession(t *testing.T) {
	svc := &SchedulingService{reservationRepo: oneReservationRepo{reservation: domain.Reservation{ID: 5, SessionID: 10}}}
	tests := []struct {
		name                     string
		reservationID, sessionID int64
		want                     error
	}{
		{"same session", 5, 10, nil},
		{"another session", 5, 11, ErrReservationNotFound},
		{"missing reservation", 6, 10, ErrReservationNotFound},
	}
	for _, tt := range tests {
		if err := svc.VerifyReservationInSession(tt.reservationID, tt.sessionID); err != tt.want {
			t.Errorf("%s: error = %v, want %v", tt.name, err, tt.want)
		}
	}
}
