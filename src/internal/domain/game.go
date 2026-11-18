package domain

import "errors"

type Cell uint8
type GameStatus uint8

const (
	Empty Cell = iota
	X
	O
)

const (
	InProgress GameStatus = iota
	Won
	Draw
)

type Game struct {
	Board      [3][3]Cell `json:"board"`
	Turn       Cell       `json:"turn"`
	Status     GameStatus `json:"status"`
	WinnerCell Cell       `json:"winner"`
}

func NewGame() *Game {
	return &Game{
		Turn:   X,
		Status: InProgress,
	}
}

func (g *Game) Move(row, col int) error {
	// Проверяем, не завершена ли игра.
	if g.Status != InProgress {
		return errors.New("game is already finished")
	}

	// Проверяем координаты. Клетка может располагаться только внутри игрового поля.
	if row < 0 || row >= 3 || col < 0 || col >= 3 {
		return errors.New("cell is outside the board")
	}

	// Проверяем, свободна ли клетка.
	if g.Board[row][col] != Empty {
		return errors.New("cell is already occupied")
	}

	// Записываем символ текущего игрока.
	g.Board[row][col] = g.Turn

	// Проверяем победителя.
	winner := g.Winner()

	if winner != Empty {
		g.WinnerCell = winner
		g.Status = Won
		g.Turn = Empty
		return nil
	}

	// Проверяем ничью
	if g.isBoardFull() {
		g.Status = Draw
		g.Turn = Empty
		return nil
	}

	// Игра продолжается - меняем игрока.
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

func (g *Game) isBoardFull() bool {
	for row := 0; row < 3; row++ {
		for col := 0; col < 3; col++ {
			if g.Board[row][col] == Empty {
				return false
			}
		}
	}

	return false
}
