// GameService is the orchestration layer for a single player action.
// It sequences two operations: move then collect. If the move fails,
// it short-circuits without touching coins.
//
// Why not put this inside Game? Game manages turn order and game lifecycle.
// GameService manages what happens during one turn. Separating them means
// each class has one reason to change.
package main

type GameService struct {
	Movement *MovementService
	Coins    *CoinService
}

func NewGameService(movement *MovementService, coins *CoinService) *GameService {
	return &GameService{
		Movement: movement,
		Coins:    coins,
	}
}

// MovePlayer returns (moved bool, err error).
// moved=false: the move itself failed; the caller should not advance the turn.
// moved=true: the move succeeded; the caller should advance the turn even if err is non-nil
// (a non-nil err here means coin respawn failed, but the player has already moved).
func (g *GameService) MovePlayer(player *Player, direction Direction) (bool, error) {
	if err := g.Movement.Move(player, direction); err != nil {
		return false, err
	}
	return true, g.Coins.Collect(player)
}
