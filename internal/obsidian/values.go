package obsidian

type Value interface {
	ToString() string
	IsTruthy() bool
	Equals(other Value) bool
	LooseEquals(other Value) bool
}
