package blocks_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestInlineMath(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		`So $x^2 + y_1$.`:                         `So x² + y₁.`,
		`$E = mc^2$`:                              `E = mc²`,
		`$\alpha \leq \beta$ and $\pi$`:           `α ≤ β and π`,
		`$\frac{a+b}{2}$`:                         `(a+b)/2`,
		`$\frac{1}{n^2}$`:                         `1/n²`,
		`$\sqrt{x}$, $\sqrt{x+1}$, $\sqrt[3]{8}$`: `√x, √(x+1), ∛8`,
		`$\sum_{i=0}^{n} x_i$`:                    `∑ᵢ₌₀ⁿ xᵢ`,
		`$x \in \mathbb{R}$`:                      `x ∈ ℝ`,
		`$\vec{v}$`:                               "v\u20d7",
		`$\sin x$ $\log(n)$`:                      `sin x log(n)`,
		`$e^{-x}$`:                                `e⁻ˣ`,
		`$\text{if } a < b$`:                      `if a \< b`,
		`$\left( a*b \right)$`:                    `( a∗b )`,
		"| $|x|$ | b |":                           "| ∣x∣ | b |",

		// What Unicode can't write on a line keeps its LaTeX.
		`$x^{\pi}$`:                       `$x^{\pi}$`,
		`$\begin{pmatrix}1\end{pmatrix}$`: `$\begin{pmatrix}1\end{pmatrix}$`,
		`$\unknown$ then $x^2$`:           `$\unknown$ then x²`,
		`$\frac{1}$`:                      `$\frac{1}$`,
		`$x^$`:                            `$x^$`,
		`$a{b$`:                           `$a{b$`,

		// No formula.
		`From $5 to $10.`:                `From $5 to $10.`,
		`$5,$6`:                          `$5,$6`,
		`\$a and b\$`:                    `\$a and b\$`,
		"`$x^2$` $HOME":                  "`$x^2$` $HOME",
		`https://example.com/$a$b`:       `https://example.com/$a$b`,
		"```\n$x^2$\n```":                "```\n$x^2$\n```",
		"$$\na ==b== $x^2$\n$$\n\n$x^2$": "$$\na ==b== $x^2$\n$$\n\nx²",
		"$$\n\n$x^2$":                    "$$\n\nx²",
	} {
		assert.Equal(t, want, render(t, &source{}, in), in)
	}
}
