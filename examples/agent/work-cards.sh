#!/bin/sh
# Works the cards that are queued for one agent, one after the other, each
# in a fresh session of a coding agent.
#
# This is a template to copy and change. kard starts no agents: something
# of yours has to look at the board, and this is the smallest such thing.
# It uses nothing but ordinary kard commands.
#
#   KARDBOARD_USER=vps-1 KARD_BOARD=~/Repos/portal-board \
#     ./work-cards.sh ~/Repos/portal
#
# KARDBOARD_USER  the agent's name, as it stands under `agents` in board.yaml
# KARD_BOARD      the board directory
# $1              the project the agent works in (default: where you are)
# EVERY           seconds between two looks at the board (default: 60)
# ONCE            if set, stop when nothing is queued instead of waiting
# AGENT_CMD       the command that gets the request as its last argument
#                 (default: claude -p)
#
# The session runs without anyone at the keyboard, so what the agent may
# do must be settled before: for Claude Code in the project's
# .claude/settings.json or with flags in AGENT_CMD, for example
#   AGENT_CMD='claude -p --permission-mode acceptEdits'
#
# Needs kard, jq and the agent's command. The agent should know the kard
# skill (skills/kard/SKILL.md).

set -eu

: "${KARDBOARD_USER:?set KARDBOARD_USER to the name of the agent}"
: "${KARD_BOARD:?set KARD_BOARD to the board directory}"
export KARDBOARD_USER KARD_BOARD

project=${1:-$PWD}
every=${EVERY:-60}
agent_cmd=${AGENT_CMD:-claude -p}

while :; do
	# Reading does not pull. On a board with sync: push this gets what the
	# others did; on other boards kard sync refuses, which is fine.
	kard sync >/dev/null 2>&1 || true

	card=$(kard list --state queued --mine --json | jq -r '.cards[0].id // empty')
	if [ -z "$card" ]; then
		[ -n "${ONCE:-}" ] && exit 0
		sleep "$every"
		continue
	fi
	column=$(kard show "$card" --json | jq -r .column)
	echo "$(date '+%F %T') $card ($column): start"

	request="You are the agent $KARDBOARD_USER on a kardboard board. Work the card $card as the kard skill says under 'Working cards as an agent': read it with 'kard show $card --json', follow agent.prompt and agent.column_prompt, report with 'kard comment', and end by moving the card to agent.next or by asking with 'kard ask'. Work on this card only."

	# A fresh session per card: nothing of the last card is in its head.
	# $agent_cmd is split into words on purpose.
	# shellcheck disable=SC2086
	(cd "$project" && KARD_CARD=$card $agent_cmd "$request") ||
		echo "$(date '+%F %T') $card: the session ended with an error"

	# An agent's work ends by moving the card on or by asking. If it did
	# neither, the card would be queued again and worked again, without
	# end. So ask in its name: the card then waits for a person.
	kard sync >/dev/null 2>&1 || true
	after=$(kard show "$card" --json 2>/dev/null | jq -r '"\(.state // "none") \(.column)"' || true)
	if [ "$after" = "queued $column" ]; then
		kard ask "$card" "The session ended without moving this card on and without a question. Please look at what is written above and say how to go on." >/dev/null
		echo "$(date '+%F %T') $card: left as it was, now waiting for a person"
	elif [ -z "$after" ]; then
		echo "$(date '+%F %T') $card: no longer on the board"
	else
		echo "$(date '+%F %T') $card: now in ${after#* }, state ${after%% *}"
	fi
done
