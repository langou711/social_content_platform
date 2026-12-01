package cache

func (c *Client) NoteDetailKey(noteID int) string {
	return c.Key("note:detail:id=%d", noteID)
}

func (c *Client) NoteListEntityKey(noteID int) string {
	return c.Key("note:list:entity:%d", noteID)
}
