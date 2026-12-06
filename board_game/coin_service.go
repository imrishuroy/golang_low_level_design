// CoinService owns the coin lifecycle: detect, collect, score, and respawn.
// It depends on CoinSpawnStrategy through an interface (DIP), so the respawn
// algorithm can be changed without touching this file.
package main

// CoinService manages the full coin lifecycle for a single player action:
// detect a coin at the player's new position, award a point, remove the coin,
// and respawn it at a fresh cell via the injected CoinSpawnStrategy.
type CoinService struct {
	Board   *Board
	Spawner CoinSpawnStrategy
}

// NewCoinService wires CoinService with the board it reads/writes and the strategy
// it uses to pick a respawn cell.
func NewCoinService(board *Board, spawner CoinSpawnStrategy) *CoinService {
	return &CoinService{
		Board:   board,
		Spawner: spawner,
	}
}

func (c *CoinService) Collect(player *Player) error {
	pos := player.Position

	if !c.Board.HasCoin(pos) {
		return nil
	}

	// Find a spawn position BEFORE removing the coin.
	// If no free cell exists, we skip collection entirely so the coin count stays stable.
	newPos, err := c.Spawner.Spawn(c.Board)
	if err != nil {
		return err
	}

	c.Board.RemoveCoin(pos)
	player.Score++
	return c.Board.PlaceCoin(newPos)
}
