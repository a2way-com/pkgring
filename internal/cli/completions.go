package cli

import (
	"fmt"
	"io"
)

const bashCompletion = `_pkgring() {
  local cur="${COMP_WORDS[COMP_CWORD]}"
  local cmd="${COMP_WORDS[1]}"
  case "$cmd" in
    install|uninstall)
      compopt -o nospace 2>/dev/null
      COMPREPLY=( $(compgen -W "brew: flatpak: npm: go: cargo: composer: relget: composeget: gearlever:" -- "$cur") ) ;;
    completions)
      COMPREPLY=( $(compgen -W "bash zsh fish" -- "$cur") ) ;;
    *)
      COMPREPLY=( $(compgen -W "list installed check install uninstall update discover clean sync edit version completions help" -- "$cur") ) ;;
  esac
}
complete -F _pkgring pkgring
`

const zshCompletion = `#compdef pkgring
_pkgring() {
  local -a commands
  commands=(list installed check install uninstall update discover clean sync edit version completions help)
  if (( CURRENT == 2 )); then
    _describe 'command' commands
  else
    case $words[2] in
      install|uninstall) compadd -S '' -- brew: flatpak: npm: go: cargo: composer: relget: composeget: gearlever: ;;
      completions)       compadd -- bash zsh fish ;;
    esac
  fi
}
_pkgring "$@"
`

const fishCompletion = `complete -c pkgring -f
complete -c pkgring -n "not __fish_seen_subcommand_from list installed check install uninstall update discover clean sync edit version completions help" -a "list installed check install uninstall update discover clean sync edit version completions help"
complete -c pkgring -n "__fish_seen_subcommand_from install uninstall" -a "brew: flatpak: npm: go: cargo: composer: relget: composeget: gearlever:" --no-space
complete -c pkgring -n "__fish_seen_subcommand_from completions" -a "bash zsh fish"
`

// completions prints a shell completion script.
func completions(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, "pkgring: completions bash|zsh|fish")
		return 1
	}
	switch args[0] {
	case "bash":
		fmt.Fprint(out, bashCompletion)
	case "zsh":
		fmt.Fprint(out, zshCompletion)
	case "fish":
		fmt.Fprint(out, fishCompletion)
	default:
		fmt.Fprintf(errOut, "pkgring: unknown shell %q (bash|zsh|fish)\n", args[0])
		return 1
	}
	return 0
}
