package app

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

// AddressInput is the body of POST and PUT /account/addresses.
type AddressInput struct {
	Label          string `json:"label"`
	AddressText    string `json:"address_text"`
	RecipientName  string `json:"recipient_name"`
	RecipientPhone string `json:"recipient_phone"`
	Comment        string `json:"comment"`
}

func (in AddressInput) clean(id string) (Address, error) {
	a := Address{ID: id}
	var err error
	if a.Label, err = limit(in.Label, 50, "название"); err != nil {
		return a, err
	}
	if a.AddressText, err = limit(in.AddressText, maxAddrText, "адрес"); err != nil {
		return a, err
	}
	if a.AddressText == "" {
		return a, invalid("bad_address", "Укажите адрес")
	}
	if a.RecipientName, err = limit(in.RecipientName, 100, "получатель"); err != nil {
		return a, err
	}
	if a.RecipientPhone, err = normPhone(in.RecipientPhone, true); err != nil {
		return a, err
	}
	if a.Comment, err = limit(in.Comment, 300, "комментарий"); err != nil {
		return a, err
	}
	return a, nil
}

// Addresses lists the addresses of the user.
func (s *Service) Addresses(ctx context.Context, userID string) ([]Address, error) {
	list, err := s.store.Addresses(ctx, userID)
	if list == nil {
		list = []Address{}
	}
	return list, err
}

// CreateAddress adds an address of the user.
func (s *Service) CreateAddress(ctx context.Context, userID string, in AddressInput) (Address, error) {
	a, err := in.clean(uuid.NewString())
	if err != nil {
		return Address{}, err
	}
	return a, s.store.CreateAddress(ctx, userID, a)
}

// UpdateAddress replaces an address. Someone else's address is 404, as if it did not exist.
func (s *Service) UpdateAddress(ctx context.Context, userID, id string, in AddressInput) (Address, error) {
	if uuid.Validate(id) != nil {
		return Address{}, errNoAddress
	}
	a, err := in.clean(id)
	if err != nil {
		return Address{}, err
	}
	if err := s.store.UpdateAddress(ctx, userID, a); err != nil {
		if errors.Is(err, ErrNotFound) {
			return Address{}, errNoAddress
		}
		return Address{}, err
	}
	return a, nil
}

// DeleteAddress removes an address of the user.
func (s *Service) DeleteAddress(ctx context.Context, userID, id string) error {
	if uuid.Validate(id) != nil {
		return errNoAddress
	}
	err := s.store.DeleteAddress(ctx, userID, id)
	if errors.Is(err, ErrNotFound) {
		return errNoAddress
	}
	return err
}
