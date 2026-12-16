# Foxes and Rabbits

A predator-prey ecosystem simulation written in Go using Ebiten.

![example.png](https://github.com/TymonJs/forest/blob/main/images/example.png)

## How It Works

- Rabbits eat grass and lose energy over time.
- Foxes hunt rabbits and lose energy over time.
- Animals can reproduce after collecting enough energy and waiting through a cooldown.
- The population chart tracks foxes, rabbits, and grass during the simulation.

The simulation uses **quadtrees** to efficiently find nearby animals. The map is divided into smaller spatial regions, reducing the number of comparisons needed to locate potential targets.

## Run

```bash
go run .
```
