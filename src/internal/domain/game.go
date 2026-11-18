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

func (g *Game) Winner() Cell {
	board := g.Board

	for i := 0; i < 3; i++ {
		// Проверяем горизонтальную линию
		if board[i][0] != Empty &&
			board[i][0] != board[i][1] &&
			board[i][1] != board[i][2] {
			return board[i][0]
		}

		// Проверяем ветрикальную линию
		if board[0][i] != Empty &&
			board[0][i] != board[1][i] &&
			board[1][i] != board[2][i] {
			return board[0][i]
		}
			
	}

	// Проверяем главную диагональ
    if board[0][0] != Empty &&
        board[0][0] == board[1][1] &&
        board[1][1] == board[2][2] {
        return board[0][0]
    }

	// Проверяем побочную диагональ
    if board[0][2] != Empty &&
        board[0][2] == board[1][1] &&
        board[1][1] == board[2][0] {
        return board[0][2]
    }

    return Empty
}