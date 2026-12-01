package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotParticipant   = errors.New("not a participant of this conversation")
	ErrNotFound         = errors.New("not found")
	ErrForbidden        = errors.New("forbidden")
	ErrUnsendExpired    = errors.New("unsend window of 1 minute has expired")
	ErrGroupLimit       = errors.New("group member limit reached")
	ErrNotGroup         = errors.New("operation only allowed on group conversations")
)

const MaxGroupMembers = 50

type ParticipantModel struct {
	UserID   string
	JoinedAt time.Time
}

type MessageModel struct {
	ID             string
	ConversationID string
	SenderID       string
	Content        string
	MediaURL       string
	MediaType      string
	SharedThreadID string
	IsUnsent       bool
	ClientID       string
	CreatedAt      time.Time
}

type ConversationModel struct {
	ID           string
	IsGroup      bool
	Name         string
	DirectKey    string
	CreatedBy    string
	Participants []ParticipantModel
	LastMessage  *MessageModel
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type MessageRepository interface {
	CreateOrGetDirect(ctx context.Context, userA, userB string) (*ConversationModel, error)
	CreateGroup(ctx context.Context, creatorID, name string, participantIDs []string) (*ConversationModel, error)
	IsParticipant(ctx context.Context, convID, userID string) (bool, error)
	GetParticipantIDs(ctx context.Context, convID string) ([]string, error)
	GetConversation(ctx context.Context, convID, userID string) (*ConversationModel, error)
	ListConversations(ctx context.Context, userID, query string, filterUserIDs []string, limit, offset int) ([]*ConversationModel, int64, error)
	DeleteConversation(ctx context.Context, convID, userID string) error
	AddParticipant(ctx context.Context, convID, actorID, targetUserID string) error
	RemoveParticipant(ctx context.Context, convID, actorID, targetUserID string) error
	SendMessage(ctx context.Context, msg *MessageModel) (*MessageModel, bool, error)
	UnsendMessage(ctx context.Context, messageID, userID string) (convID string, err error)
	ListMessages(ctx context.Context, convID, userID string, cursorTime *time.Time, cursorID string, afterTime *time.Time, limit int) ([]*MessageModel, string, bool, error)
	SearchMessages(ctx context.Context, userID, query, convID string, limit, offset int) ([]*MessageModel, int64, error)
}

type pgMessageRepo struct {
	pool *pgxpool.Pool
}

func NewMessageRepository(pool *pgxpool.Pool) MessageRepository {
	return &pgMessageRepo{pool: pool}
}

func makeDirectKey(a, b string) string {
	if a < b {
		return a + ":" + b
	}
	return b + ":" + a
}

func (r *pgMessageRepo) CreateOrGetDirect(ctx context.Context, userA, userB string) (*ConversationModel, error) {
	directKey := makeDirectKey(userA, userB)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var convID string
	err = tx.QueryRow(ctx, `
		INSERT INTO conversations (is_group, name, direct_key, created_by)
		VALUES (false, '', $1, $2::uuid)
		ON CONFLICT (direct_key) DO UPDATE SET updated_at = conversations.updated_at
		RETURNING id
	`, directKey, userA).Scan(&convID)
	if err != nil {
		return nil, fmt.Errorf("upsert direct conversation: %w", err)
	}

	for _, uid := range []string{userA, userB} {
		if _, err := tx.Exec(ctx, `
			INSERT INTO conversation_participants (conversation_id, user_id)
			VALUES ($1::uuid, $2::uuid)
			ON CONFLICT (conversation_id, user_id) DO NOTHING
		`, convID, uid); err != nil {
			return nil, fmt.Errorf("add direct participant: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return r.GetConversation(ctx, convID, userA)
}

func (r *pgMessageRepo) CreateGroup(ctx context.Context, creatorID, name string, participantIDs []string) (*ConversationModel, error) {
	unique := make(map[string]bool)
	unique[creatorID] = true
	ordered := []string{creatorID}
	for _, id := range participantIDs {
		if id != "" && !unique[id] {
			unique[id] = true
			ordered = append(ordered, id)
		}
	}
	if len(ordered) > MaxGroupMembers {
		return nil, ErrGroupLimit
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var convID string
	err = tx.QueryRow(ctx, `
		INSERT INTO conversations (is_group, name, direct_key, created_by)
		VALUES (true, $1, NULL, $2::uuid)
		RETURNING id
	`, name, creatorID).Scan(&convID)
	if err != nil {
		return nil, fmt.Errorf("create group conversation: %w", err)
	}

	for _, uid := range ordered {
		if _, err := tx.Exec(ctx, `
			INSERT INTO conversation_participants (conversation_id, user_id)
			VALUES ($1::uuid, $2::uuid)
			ON CONFLICT (conversation_id, user_id) DO NOTHING
		`, convID, uid); err != nil {
			return nil, fmt.Errorf("add group participant: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return r.GetConversation(ctx, convID, creatorID)
}

func (r *pgMessageRepo) IsParticipant(ctx context.Context, convID, userID string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM conversation_participants
			WHERE conversation_id = $1::uuid AND user_id = $2::uuid
		)
	`, convID, userID).Scan(&exists)
	return exists, err
}

func (r *pgMessageRepo) GetParticipantIDs(ctx context.Context, convID string) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT user_id::text FROM conversation_participants
		WHERE conversation_id = $1::uuid
	`, convID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (r *pgMessageRepo) GetConversation(ctx context.Context, convID, userID string) (*ConversationModel, error) {
	ok, err := r.IsParticipant(ctx, convID, userID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotParticipant
	}

	c := &ConversationModel{}
	var directKey *string
	err = r.pool.QueryRow(ctx, `
		SELECT id::text, is_group, name, direct_key, created_by::text, created_at, updated_at
		FROM conversations
		WHERE id = $1::uuid
	`, convID).Scan(&c.ID, &c.IsGroup, &c.Name, &directKey, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if directKey != nil {
		c.DirectKey = *directKey
	}

	pRows, err := r.pool.Query(ctx, `
		SELECT user_id::text, joined_at
		FROM conversation_participants
		WHERE conversation_id = $1::uuid
		ORDER BY joined_at ASC
	`, convID)
	if err != nil {
		return nil, err
	}
	defer pRows.Close()

	for pRows.Next() {
		var p ParticipantModel
		if err := pRows.Scan(&p.UserID, &p.JoinedAt); err != nil {
			return nil, err
		}
		c.Participants = append(c.Participants, p)
	}

	m := &MessageModel{}
	err = r.pool.QueryRow(ctx, `
		SELECT m.id::text, m.conversation_id::text, m.sender_id::text, m.content, m.media_url, m.media_type, m.shared_thread_id, m.is_unsent, m.client_id, m.created_at
		FROM messages m
		JOIN conversation_participants cp ON cp.conversation_id = m.conversation_id AND cp.user_id = $2::uuid
		WHERE m.conversation_id = $1::uuid
		  AND (cp.cleared_at IS NULL OR m.created_at > cp.cleared_at)
		ORDER BY m.created_at DESC, m.id DESC
		LIMIT 1
	`, convID, userID).Scan(
		&m.ID, &m.ConversationID, &m.SenderID, &m.Content, &m.MediaURL, &m.MediaType,
		&m.SharedThreadID, &m.IsUnsent, &m.ClientID, &m.CreatedAt,
	)
	if err == nil {
		c.LastMessage = m
	}

	return c, nil
}

func (r *pgMessageRepo) ListConversations(ctx context.Context, userID, query string, filterUserIDs []string, limit, offset int) ([]*ConversationModel, int64, error) {
	if limit <= 0 || limit > 50 {
		limit = 25
	}
	if offset < 0 {
		offset = 0
	}

	whereParts := []string{
		`cp.user_id = $1::uuid`,
		`(cp.cleared_at IS NULL OR EXISTS (SELECT 1 FROM messages m WHERE m.conversation_id = c.id AND m.created_at > cp.cleared_at))`,
	}
	args := []any{userID}
	argIdx := 2

	trimmedQ := strings.TrimSpace(query)
	if trimmedQ != "" || len(filterUserIDs) > 0 {
		var matchConds []string
		if trimmedQ != "" {
			qPattern := "%" + trimmedQ + "%"
			matchConds = append(matchConds, fmt.Sprintf(`c.name ILIKE $%d`, argIdx))
			matchConds = append(matchConds, fmt.Sprintf(`EXISTS (SELECT 1 FROM messages m WHERE m.conversation_id = c.id AND m.is_unsent = false AND (cp.cleared_at IS NULL OR m.created_at > cp.cleared_at) AND m.content ILIKE $%d)`, argIdx))
			args = append(args, qPattern)
			argIdx++
		}
		if len(filterUserIDs) > 0 {
			matchConds = append(matchConds, fmt.Sprintf(`EXISTS (SELECT 1 FROM conversation_participants cp2 WHERE cp2.conversation_id = c.id AND cp2.user_id = ANY($%d::uuid[]))`, argIdx))
			args = append(args, filterUserIDs)
			argIdx++
		}
		whereParts = append(whereParts, "("+strings.Join(matchConds, " OR ")+")")
	}

	whereSQL := strings.Join(whereParts, " AND ")

	var total int64
	countSQL := fmt.Sprintf(`
		SELECT COUNT(*)
		FROM conversations c
		JOIN conversation_participants cp ON cp.conversation_id = c.id
		WHERE %s
	`, whereSQL)
	if err := r.pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count conversations: %w", err)
	}

	listSQL := fmt.Sprintf(`
		SELECT c.id::text
		FROM conversations c
		JOIN conversation_participants cp ON cp.conversation_id = c.id
		WHERE %s
		ORDER BY c.updated_at DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, argIdx, argIdx+1)
	args = append(args, limit, offset)

	rows, err := r.pool.Query(ctx, listSQL, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list conversations: %w", err)
	}
	defer rows.Close()

	var convIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, 0, err
		}
		convIDs = append(convIDs, id)
	}

	result := make([]*ConversationModel, 0, len(convIDs))
	for _, cid := range convIDs {
		conv, err := r.GetConversation(ctx, cid, userID)
		if err == nil {
			result = append(result, conv)
		}
	}

	return result, total, nil
}

func (r *pgMessageRepo) DeleteConversation(ctx context.Context, convID, userID string) error {
	res, err := r.pool.Exec(ctx, `
		UPDATE conversation_participants
		SET cleared_at = NOW()
		WHERE conversation_id = $1::uuid AND user_id = $2::uuid
	`, convID, userID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotParticipant
	}
	return nil
}

func (r *pgMessageRepo) AddParticipant(ctx context.Context, convID, actorID, targetUserID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var isGroup bool
	var createdBy string
	err = tx.QueryRow(ctx, `
		SELECT is_group, created_by::text
		FROM conversations
		WHERE id = $1::uuid
	`, convID).Scan(&isGroup, &createdBy)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if !isGroup {
		return ErrNotGroup
	}
	if createdBy != actorID {
		return ErrForbidden
	}

	var count int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM conversation_participants WHERE conversation_id = $1::uuid
	`, convID).Scan(&count); err != nil {
		return err
	}
	if count >= MaxGroupMembers {
		return ErrGroupLimit
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO conversation_participants (conversation_id, user_id)
		VALUES ($1::uuid, $2::uuid)
		ON CONFLICT (conversation_id, user_id) DO NOTHING
	`, convID, targetUserID); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *pgMessageRepo) RemoveParticipant(ctx context.Context, convID, actorID, targetUserID string) error {
	var isGroup bool
	var createdBy string
	err := r.pool.QueryRow(ctx, `
		SELECT is_group, created_by::text
		FROM conversations
		WHERE id = $1::uuid
	`, convID).Scan(&isGroup, &createdBy)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if !isGroup {
		return ErrNotGroup
	}

	if actorID != targetUserID {
		if createdBy != actorID {
			return ErrForbidden
		}
	}

	res, err := r.pool.Exec(ctx, `
		DELETE FROM conversation_participants
		WHERE conversation_id = $1::uuid AND user_id = $2::uuid
	`, convID, targetUserID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotParticipant
	}
	return nil
}

func (r *pgMessageRepo) SendMessage(ctx context.Context, msg *MessageModel) (*MessageModel, bool, error) {
	ok, err := r.IsParticipant(ctx, msg.ConversationID, msg.SenderID)
	if err != nil {
		return nil, false, err
	}
	if !ok {
		return nil, false, ErrNotParticipant
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback(ctx)

	out := &MessageModel{}
	if msg.ClientID != "" {
		err = tx.QueryRow(ctx, `
			INSERT INTO messages (conversation_id, sender_id, content, media_url, media_type, shared_thread_id, client_id)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7)
			ON CONFLICT (conversation_id, sender_id, client_id) WHERE client_id != '' DO NOTHING
			RETURNING id::text, conversation_id::text, sender_id::text, content, media_url, media_type, shared_thread_id, is_unsent, client_id, created_at
		`, msg.ConversationID, msg.SenderID, msg.Content, msg.MediaURL, msg.MediaType, msg.SharedThreadID, msg.ClientID).Scan(
			&out.ID, &out.ConversationID, &out.SenderID, &out.Content, &out.MediaURL, &out.MediaType,
			&out.SharedThreadID, &out.IsUnsent, &out.ClientID, &out.CreatedAt,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			err = tx.QueryRow(ctx, `
				SELECT id::text, conversation_id::text, sender_id::text, content, media_url, media_type, shared_thread_id, is_unsent, client_id, created_at
				FROM messages
				WHERE conversation_id = $1::uuid AND sender_id = $2::uuid AND client_id = $3
			`, msg.ConversationID, msg.SenderID, msg.ClientID).Scan(
				&out.ID, &out.ConversationID, &out.SenderID, &out.Content, &out.MediaURL, &out.MediaType,
				&out.SharedThreadID, &out.IsUnsent, &out.ClientID, &out.CreatedAt,
			)
			if err != nil {
				return nil, false, err
			}
			_ = tx.Commit(ctx)
			return out, true, nil
		}
		if err != nil {
			return nil, false, err
		}
	} else {
		err = tx.QueryRow(ctx, `
			INSERT INTO messages (conversation_id, sender_id, content, media_url, media_type, shared_thread_id, client_id)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, '')
			RETURNING id::text, conversation_id::text, sender_id::text, content, media_url, media_type, shared_thread_id, is_unsent, client_id, created_at
		`, msg.ConversationID, msg.SenderID, msg.Content, msg.MediaURL, msg.MediaType, msg.SharedThreadID).Scan(
			&out.ID, &out.ConversationID, &out.SenderID, &out.Content, &out.MediaURL, &out.MediaType,
			&out.SharedThreadID, &out.IsUnsent, &out.ClientID, &out.CreatedAt,
		)
		if err != nil {
			return nil, false, err
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE conversations SET updated_at = NOW() WHERE id = $1::uuid
	`, msg.ConversationID); err != nil {
		return nil, false, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, false, err
	}
	return out, false, nil
}

func (r *pgMessageRepo) UnsendMessage(ctx context.Context, messageID, userID string) (string, error) {
	var convID, senderID string
	var isUnsent bool
	var withinWindow bool

	err := r.pool.QueryRow(ctx, `
		SELECT m.conversation_id::text, m.sender_id::text, m.is_unsent, (NOW() - m.created_at <= INTERVAL '60 seconds')
		FROM messages m
		JOIN conversation_participants cp ON cp.conversation_id = m.conversation_id AND cp.user_id = $2::uuid
		WHERE m.id = $1::uuid
	`, messageID, userID).Scan(&convID, &senderID, &isUnsent, &withinWindow)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}

	if senderID != userID {
		return "", ErrForbidden
	}
	if !withinWindow {
		return "", ErrUnsendExpired
	}

	_, err = r.pool.Exec(ctx, `
		UPDATE messages
		SET content = '', media_url = '', media_type = '', shared_thread_id = '', is_unsent = true
		WHERE id = $1::uuid AND sender_id = $2::uuid
	`, messageID, userID)
	if err != nil {
		return "", err
	}

	return convID, nil
}

func (r *pgMessageRepo) ListMessages(ctx context.Context, convID, userID string, cursorTime *time.Time, cursorID string, afterTime *time.Time, limit int) ([]*MessageModel, string, bool, error) {
	ok, err := r.IsParticipant(ctx, convID, userID)
	if err != nil {
		return nil, "", false, err
	}
	if !ok {
		return nil, "", false, ErrNotParticipant
	}

	if limit <= 0 || limit > 50 {
		limit = 30
	}

	var rows pgx.Rows
	if afterTime != nil {
		rows, err = r.pool.Query(ctx, `
			SELECT m.id::text, m.conversation_id::text, m.sender_id::text, m.content, m.media_url, m.media_type, m.shared_thread_id, m.is_unsent, m.client_id, m.created_at
			FROM messages m
			JOIN conversation_participants cp ON cp.conversation_id = m.conversation_id AND cp.user_id = $2::uuid
			WHERE m.conversation_id = $1::uuid
			  AND (cp.cleared_at IS NULL OR m.created_at > cp.cleared_at)
			  AND m.created_at > $3
			ORDER BY m.created_at ASC, m.id ASC
			LIMIT $4
		`, convID, userID, *afterTime, limit)
	} else if cursorTime != nil && cursorID != "" {
		rows, err = r.pool.Query(ctx, `
			SELECT m.id::text, m.conversation_id::text, m.sender_id::text, m.content, m.media_url, m.media_type, m.shared_thread_id, m.is_unsent, m.client_id, m.created_at
			FROM messages m
			JOIN conversation_participants cp ON cp.conversation_id = m.conversation_id AND cp.user_id = $2::uuid
			WHERE m.conversation_id = $1::uuid
			  AND (cp.cleared_at IS NULL OR m.created_at > cp.cleared_at)
			  AND (m.created_at, m.id) < ($3, $4::uuid)
			ORDER BY m.created_at DESC, m.id DESC
			LIMIT $5
		`, convID, userID, *cursorTime, cursorID, limit+1)
	} else {
		rows, err = r.pool.Query(ctx, `
			SELECT m.id::text, m.conversation_id::text, m.sender_id::text, m.content, m.media_url, m.media_type, m.shared_thread_id, m.is_unsent, m.client_id, m.created_at
			FROM messages m
			JOIN conversation_participants cp ON cp.conversation_id = m.conversation_id AND cp.user_id = $2::uuid
			WHERE m.conversation_id = $1::uuid
			  AND (cp.cleared_at IS NULL OR m.created_at > cp.cleared_at)
			ORDER BY m.created_at DESC, m.id DESC
			LIMIT $3
		`, convID, userID, limit+1)
	}
	if err != nil {
		return nil, "", false, err
	}
	defer rows.Close()

	var list []*MessageModel
	for rows.Next() {
		m := &MessageModel{}
		if err := rows.Scan(
			&m.ID, &m.ConversationID, &m.SenderID, &m.Content, &m.MediaURL, &m.MediaType,
			&m.SharedThreadID, &m.IsUnsent, &m.ClientID, &m.CreatedAt,
		); err != nil {
			return nil, "", false, err
		}
		list = append(list, m)
	}

	hasMore := false
	nextCursor := ""
	if afterTime == nil && len(list) > limit {
		hasMore = true
		list = list[:limit]
	}
	if len(list) > 0 && afterTime == nil {
		last := list[len(list)-1]
		nextCursor = last.CreatedAt.Format(time.RFC3339Nano) + "|" + last.ID
	}

	return list, nextCursor, hasMore, nil
}

func (r *pgMessageRepo) SearchMessages(ctx context.Context, userID, query, convID string, limit, offset int) ([]*MessageModel, int64, error) {
	if limit <= 0 || limit > 50 {
		limit = 25
	}
	if offset < 0 {
		offset = 0
	}

	if convID != "" {
		ok, err := r.IsParticipant(ctx, convID, userID)
		if err != nil {
			return nil, 0, err
		}
		if !ok {
			return nil, 0, ErrNotParticipant
		}
	}

	pattern := "%" + strings.TrimSpace(query) + "%"
	where := `cp.user_id = $1::uuid AND m.is_unsent = false AND (cp.cleared_at IS NULL OR m.created_at > cp.cleared_at) AND m.content ILIKE $2`
	args := []any{userID, pattern}
	argIdx := 3

	if convID != "" {
		where += fmt.Sprintf(` AND m.conversation_id = $%d::uuid`, argIdx)
		args = append(args, convID)
		argIdx++
	}

	var total int64
	if err := r.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*)
		FROM messages m
		JOIN conversation_participants cp ON cp.conversation_id = m.conversation_id
		WHERE %s
	`, where), args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT m.id::text, m.conversation_id::text, m.sender_id::text, m.content, m.media_url, m.media_type, m.shared_thread_id, m.is_unsent, m.client_id, m.created_at
		FROM messages m
		JOIN conversation_participants cp ON cp.conversation_id = m.conversation_id
		WHERE %s
		ORDER BY m.created_at DESC, m.id DESC
		LIMIT $%d OFFSET $%d
	`, where, argIdx, argIdx+1), append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var list []*MessageModel
	for rows.Next() {
		m := &MessageModel{}
		if err := rows.Scan(
			&m.ID, &m.ConversationID, &m.SenderID, &m.Content, &m.MediaURL, &m.MediaType,
			&m.SharedThreadID, &m.IsUnsent, &m.ClientID, &m.CreatedAt,
		); err != nil {
			return nil, 0, err
		}
		list = append(list, m)
	}

	return list, total, nil
}
