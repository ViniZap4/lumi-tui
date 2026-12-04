package i18n

// Error is a sentinel error whose text is a catalog message, read in the
// interface language each time it is printed. Being a comparable value,
// errors.Is and == keep working (var ErrX = i18n.Error(SomeKey)).
type Error Key

func (e Error) Error() string { return T(Key(e)) }
