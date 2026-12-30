# claude-sessions

TUI per creare, ritrovare e riprendere sessioni di Claude Code, organizzate per progetto.

## Installazione

```bash
go install .
# opzionale: alias corto
echo "alias cs=claude-sessions" >> ~/.zshrc
```

## Uso

```
claude-sessions [-root ~/Projects] [-store ~/.config/claude-sessions/sessions.json]
                [-scratch-dir ~/.config/claude-sessions/misc]
                [-scratch-3bmeteo-dir ~/.config/claude-sessions/3bmeteo] [-claude claude]
                [-restore]
```

Menu iniziale:

- **Nuova sessione**: scegli il progetto, dai un titolo → parte `claude --session-id <uuid> --name <titolo>` nella cartella del progetto.
- **Progetti**: lista dei repository in `-root`, con i repository pinnati in cima (★).
- **Scratch 3Bmeteo** e **Scratch Misc**: sessioni non legate a un repository, eseguite in `-scratch-3bmeteo-dir` e
  `-scratch-dir`. `m` sposta una sessione nell'altro scratch.
- **Skill**: le skill di Claude che hai creato, globali (`~/.claude/skills/<nome>/SKILL.md`) e dei progetti
  (`<progetto>/.claude/skills/<nome>/SKILL.md`), raggruppate. Le skill sincronizzate da claude.ai
  (`~/.claude/skills/synced/`) sono escluse.

Tasti:

| Dove | Tasto | Azione |
|---|---|---|
| ovunque | `enter`/`l` | apri (le sessioni si aprono in una nuova tab in iTerm2 e Terminal.app, altrimenti qui) |
| ovunque | `esc`/`h` | indietro |
| ovunque | `/` | filtra |
| menu | `R` | riapri, ognuna in una nuova tab, le sessioni aperte prima dello spegnimento |
| menu | `X` | ignora le sessioni da riaprire |
| progetti | `n` | nuova sessione nel progetto selezionato |
| progetti | `p` | pin / unpin del progetto |
| progetti | `P` | mostra / nascondi i progetti non pinnati (la scelta resta salvata; `/` cerca comunque in tutti) |
| sessioni | `t` | apri nella tab attuale |
| sessioni | `n` | nuova sessione |
| sessioni | `a` | archivia / ripristina la sessione |
| sessioni | `A` | mostra / nascondi le archiviate |
| sessioni | `r` | rinomina |
| sessioni | `m` | sposta la sessione nell'altro scratch (solo nelle sezioni Scratch) |
| sessioni | `d` | rimuovi dalla lista (il transcript di Claude non viene cancellato) |
| skill | `enter`/`l` | mostra il contenuto di `SKILL.md` (`j`/`k` per scorrere) |
| skill | `e` | apri `SKILL.md` in `$VISUAL`/`$EDITOR` |

Nella schermata del titolo: `enter` apre la sessione in una nuova tab, `ctrl+t` qui.

Quando chiudi Claude (`/exit`) aperto nella tab attuale torni alla TUI.

## Riaprire le sessioni dopo uno spegnimento

Ogni sessione viene segnata come aperta (`opened_at` in `sessions.json`) quando parte Claude, e il segno viene tolto
quando esci da Claude. Se il Mac si spegne o la tab viene chiusa con Claude in esecuzione il segno resta: al prossimo
avvio il menu di `cs` elenca quelle sessioni, `R` le riapre e `X` le ignora. `claude-sessions -restore` le riapre
subito, senza passare dal menu. Le sessioni archiviate vengono saltate.

## Più sessioni in contemporanea

- Le sessioni già aperte in un'altra tab sono segnate con ● e "aperta in un'altra tab" (rilevate dai processi `claude`
  in esecuzione, aggiornate ogni 2 secondi).
- Non si possono aprire due volte: `enter`/`t` su una sessione aperta porta in primo piano la sua tab.
- `enter` (e `enter` nella schermata del titolo) apre una nuova tab con `claude-sessions -open <id> -close-on-exit`: quando chiudi Claude
  la tab si chiude e torni alla tab di `cs` da cui l'hai aperta (se Claude termina con un errore la tab resta aperta
  con il messaggio). In Terminal.app la tab si chiude solo se nel profilo, scheda Shell, "Quando la shell termina" è
  impostato su "Chiudi se la shell è terminata correttamente"; iTerm2 la chiude già di default.
- Le tab funzionano in iTerm2 e Terminal.app
  (riconosciuti da `TERM_PROGRAM`):
  - iTerm2: la tab viene creata via AppleScript; la prima volta macOS può chiedere il permesso di Automazione.
  - Terminal.app: la tab viene aperta simulando `⌘T`, serve il permesso Accessibilità per Terminal
    (Impostazioni di Sistema → Privacy e sicurezza → Accessibilità).
