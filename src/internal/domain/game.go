package domain

import "errors"

type Cell uint8

const (
	Empty Cell = iota
	X
	O
)

type Game struct {
	Board [3][3]Cell
	Turn Cell
}

func NewGame() *Game {
	return &Game{
		Turn: X,
	}
}

func (g *Game) Move(row, col int) error {
	if row < 0 || row >= 3 || col < 0 || col >= 3 {
		return errors.New("cell is outside the board")
	}

	if g.Board[row][col] != Empty {
		return errors.New("cell is already occupied")
	}

	g.Board[row][col] = g.Turn

	if g.Turn == X {
		g.Turn = 0
	} else {
		g.Turn = X
	}

	return nil
}