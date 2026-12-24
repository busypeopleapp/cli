# images

Finds how the terminal shows pictures, and prints them. bp uses no image library: Bubble Tea v2 draws images natively (`tea.View.Images`), and this package asks the terminal which protocol it speaks, the same way Bubble Tea does, so that `bp doctor` can report it, and prints pictures outside views with the encoders of `charmbracelet/x/ansi` (kitty, iTerm2, sixel) or half-blocks.

## Usage

```go
support, err := images.Detect(ctx, images.Terminal{
	In: os.Stdin, Out: os.Stdout, Getenv: os.Getenv,
	Profile: printer.Profile(), Forced: forced,
})
```

`Detect` runs an empty inline Bubble Tea program that sends Bubble Tea's image queries (kitty graphics, XTVERSION, cell size, DA1) and waits for its `ImageSupportMsg`, for at most one second or until `ctx` ends. Two corrections are made to Bubble Tea's choice:

- **Stale terminal variables:** `Environ` hands the program only the terminal's variables, and drops `LC_TERMINAL` when `TERM_PROGRAM` names another terminal (VS Code launched from iTerm2 inherits `LC_TERMINAL=iTerm2`).
- **VS Code:** it answers sixel when its images are on, but also draws iTerm2 images, which are sharper and lighter: `Detect` prefers iTerm2 there, unless the protocol is forced.

| Function / type                                          | Does                                                                                                                                                                 |
|----------------------------------------------------------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `Protocol`                                               | `Auto` (empty), `Kitty`, `ITerm` (`iterm`), `Sixel`, `Blocks` (half-blocks)                                                                                          |
| `ParseProtocol`                                          | The protocol of a config value; `ErrInvalidProtocol` otherwise                                                                                                       |
| `Protocol.Tea`                                           | Bubble Tea's protocol, for `tea.WithImageProtocol`                                                                                                                   |
| `Terminal`                                               | The streams, environment, color profile and forced protocol to detect with                                                                                           |
| `Detect`, `Support`                                      | The protocol, the cell size in pixels, and whether it was forced                                                                                                     |
| `ErrNoAnswer`                                            | The program ended without an answer                                                                                                                                  |
| `Environ`                                                | The terminal's variables, for `tea.WithEnvironment`                                                                                                                  |
| `Decode`, `ErrEmpty`                                     | A PNG, JPEG, GIF or WebP picture                                                                                                                                     |
| `Support.Cells`, `DefaultCellWidth`, `DefaultCellHeight` | The cell size in pixels, 10×20 when the terminal didn't give it                                                                                                      |
| `Support.Box`                                            | The box in cells a picture is drawn in: at most so many columns, never wider than the picture, its proportions kept                                                  |
| `Support.Encode`                                         | What draws a picture at the cursor in a box, with the protocol; the cursor ends on the line below. Half-blocks leave transparent pixels to the terminal's background |

Kitty graphics need at least 256 colors: give `Terminal.Profile` when known.

## Dependencies

None of bp's packages; `golang.org/x/image` for scaling and WebP.

## Configuration

| Source                                                  | Default  | Does                                            |
|---------------------------------------------------------|----------|-------------------------------------------------|
| `images` key of `config.toml`, then `BP_IMAGES`         | detected | Forces `kitty`, `iterm`, `sixel` or `blocks`    |
| `TERM`, `TERM_PROGRAM`, `LC_TERMINAL`, `TMUX`, `STY`... | read     | Bubble Tea's choice, with the corrections above |
