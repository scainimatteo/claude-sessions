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
                [-scratch-dir ~/.config/claude-sessions/misc] [-claude claude]
```

Menu iniziale:

- **Nuova sessione**: scegli il progetto, dai un titolo → parte `claude --session-id <uuid> --name <titolo>` nella cartella del progetto.
- **Progetti**: lista dei repository in `-root`, con i repository pinnati in cima (★).
- **Scratch**: sessioni non legate a un repository, eseguite in `-scratch-dir`.

Tasti:

| Dove | Tasto | Azione |
|---|---|---|
| ovunque | `enter`/`l` | apri / riprendi |
| ovunque | `esc`/`h` | indietro |
| ovunque | `/` | filtra |
| progetti | `n` | nuova sessione nel progetto selezionato |
| progetti | `p` | pin / unpin del progetto |
| progetti | `P` | mostra / nascondi i progetti non pinnati (la scelta resta salvata; `/` cerca comunque in tutti) |
| sessioni | `t` | apri in una nuova tab (iTerm2 o Terminal.app) |
| sessioni | `n` | nuova sessione |
| sessioni | `a` | archivia / ripristina la sessione |
| sessioni | `A` | mostra / nascondi le archiviate |
| sessioni | `r` | rinomina |
| sessioni | `d` | rimuovi dalla lista (il transcript di Claude non viene cancellato) |

Nella schermata del titolo: `enter` apre la sessione qui, `ctrl+t` in una nuova tab.

Quando chiudi Claude (`/exit`) torni alla TUI.

## Più sessioni in contemporanea

- Le sessioni già aperte in un'altra tab sono segnate con ● e "aperta in un'altra tab" (rilevate dai processi `claude`
  in esecuzione, aggiornate ogni 2 secondi).
- Non si possono aprire due volte: `enter`/`t` su una sessione aperta porta in primo piano la sua tab.
- `t` e `ctrl+t` aprono una nuova tab con `claude-sessions -open <id> -close-on-exit`: quando chiudi Claude
  la tab si chiude e torni alla tab di `cs` da cui l'hai aperta (se Claude termina con un errore la tab resta aperta
  con il messaggio). In Terminal.app la tab si chiude solo se nel profilo, scheda Shell, "Quando la shell termina" è
  impostato su "Chiudi se la shell è terminata correttamente"; iTerm2 la chiude già di default.
- Le tab funzionano in iTerm2 e Terminal.app
  (riconosciuti da `TERM_PROGRAM`):
  - iTerm2: la tab viene creata via AppleScript; la prima volta macOS può chiedere il permesso di Automazione.
  - Terminal.app: la tab viene aperta simulando `⌘T`, serve il permesso Accessibilità per Terminal
    (Impostazioni di Sistema → Privacy e sicurezza → Accessibilità).
