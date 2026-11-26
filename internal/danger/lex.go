// Reading a shell line into commands, closely enough for the danger list:
// quotes and backslashes are honoured, and the line is split at ;, &, |,
// &&, ||, newlines and parentheses. Expansions ($VAR, $(...)) are left as
// they are written, since their values are only known to the shell.
package danger

// commands splits line into simple commands, each as its words.
func commands(line string) [][]string {
	var out [][]string
	var cur []string
	var word []byte
	inWord := false
	flushWord := func() {
		if inWord {
			cur = append(cur, string(word))
			word, inWord = word[:0], false
		}
	}
	flushCmd := func() {
		flushWord()
		if len(cur) > 0 {
			out = append(out, cur)
			cur = nil
		}
	}
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch c {
		case '\'':
			inWord = true
			j := i + 1
			for j < len(line) && line[j] != '\'' {
				word = append(word, line[j])
				j++
			}
			i = j
		case '"':
			inWord = true
			j := i + 1
			for j < len(line) && line[j] != '"' {
				if line[j] == '\\' && j+1 < len(line) {
					j++
				}
				word = append(word, line[j])
				j++
			}
			i = j
		case '\\':
			if i+1 < len(line) {
				i++
				if line[i] != '\n' {
					word, inWord = append(word, line[i]), true
				}
			}
		case ' ', '\t':
			flushWord()
		case ';', '&', '|', '\n', '(', ')', '`':
			flushCmd()
		case '#':
			if !inWord {
				// A comment runs to the end of the line.
				for i < len(line) && line[i] != '\n' {
					i++
				}
				flushCmd()
				continue
			}
			word = append(word, c)
		default:
			word, inWord = append(word, c), true
		}
	}
	flushCmd()
	// A "{" or "}" of a group is not a command.
	for i, cmd := range out {
		for len(cmd) > 0 && (cmd[0] == "{" || cmd[0] == "!") {
			cmd = cmd[1:]
		}
		out[i] = cmd
	}
	return out
}

// words splits one line into its words, unquoted.
func words(line string) []string {
	var all []string
	for _, c := range commands(line) {
		all = append(all, c...)
	}
	return all
}
