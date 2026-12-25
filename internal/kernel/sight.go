package kernel

import "context"

// Sight tells which customers the person who asks may see. A nil Sight, or a nil answer, is everybody.
// Reading keeps to it in the domains themselves. What may be written is up to the guard of the product.
type Sight func(ctx context.Context) (func(customerID string) bool, error)

// Of returns a test for customers.
func (s Sight) Of(ctx context.Context) (func(customerID string) bool, error) {
	if s != nil {
		if see, err := s(ctx); see != nil || err != nil {
			return see, err
		}
	}
	return func(string) bool { return true }, nil
}

// Look hides what belongs to a customer of somebody else as if it were not there.
func (s Sight) Look(ctx context.Context, customerID string) error {
	see, err := s.Of(ctx)
	if err == nil && !see(customerID) {
		err = NotFound("")
	}
	return err
}
