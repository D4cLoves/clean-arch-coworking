package domain

import "errors"

var (
	ErrRoomUnavailable    = errors.New("room already booked for this period")
	ErrInvalidRange       = errors.New("invalid date range")
	ErrWrongState         = errors.New("booking in wrong state")
	ErrBookingNotFound    = errors.New("booking not found")
	ErrInvalidTransaction = errors.New("invalid payment transaction")
	ErrBookingAlreadyPaid = errors.New("booking already paid")
	ErrAlreadyCancelled   = errors.New("booking already cancelled")
)
