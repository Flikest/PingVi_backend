package repository

import (
	"context"
	"strings"
	"time"

	"github.com/Flikest/PingVi_backend/internal/delivery/dto"
	"github.com/gocql/gocql"
)

func makePrefixAndLower(name string) (prefix, nameLower string, ok bool) {
	nameLower = strings.ToLower(strings.TrimSpace(name))
	runes := []rune(nameLower)
	if len(runes) < 2 {
		return "", "", false
	}
	return string(runes[:2]), nameLower, true
}

func (r *RepositoryMessenger) upsertPublicCommunity(
	ctx context.Context,
	id gocql.UUID,
	commType string,
	name string,
	description string,
	avatars []string,
	ownerID gocql.UUID,
	createdAt time.Time,
) error {
	prefix, nameLower, ok := makePrefixAndLower(name)
	if !ok {
		return nil
	}

	q := r.Session.ContextQuery(ctx,
		`INSERT INTO messenger_keyspace.public_communities_by_prefix
		 (prefix, name_lower, community_id, community_type, name, description, avatar_urls, owner_id, created_at)
		 VALUES (:prefix, :name_lower, :community_id, :community_type, :name, :description, :avatar_urls, :owner_id, :created_at)`,
		[]string{":prefix", ":name_lower", ":community_id", ":community_type", ":name", ":description", ":avatar_urls", ":owner_id", ":created_at"},
	).BindMap(map[string]interface{}{
		":prefix":         prefix,
		":name_lower":     nameLower,
		":community_id":   id,
		":community_type": commType,
		":name":           name,
		":description":    description,
		":avatar_urls":    avatars,
		":owner_id":       ownerID,
		":created_at":     createdAt,
	})

	return q.ExecRelease()
}

func (r *RepositoryMessenger) deletePublicCommunity(ctx context.Context, id gocql.UUID, name string) error {
	prefix, nameLower, ok := makePrefixAndLower(name)
	if !ok {
		return nil
	}

	q := r.Session.ContextQuery(ctx,
		`DELETE FROM messenger_keyspace.public_communities_by_prefix
		 WHERE prefix = :prefix AND name_lower = :name_lower AND community_id = :community_id`,
		[]string{":prefix", ":name_lower", ":community_id"},
	).BindMap(map[string]interface{}{
		":prefix":       prefix,
		":name_lower":   nameLower,
		":community_id": id,
	})

	return q.ExecRelease()
}

func (r *RepositoryMessenger) SearchPublicCommunities(ctx context.Context, query string, limit int) ([]dto.SearchedCommunity, error) {
	prefix, queryLower, ok := makePrefixAndLower(query)
	if !ok {
		return []dto.SearchedCommunity{}, nil
	}

	upperBound := queryLower + "\uffff"

	q := r.Session.ContextQuery(ctx,
		`SELECT community_id, community_type, name, description, avatar_urls, owner_id, created_at
		 FROM messenger_keyspace.public_communities_by_prefix
		 WHERE prefix = :prefix AND name_lower >= :lower AND name_lower < :upper
		 LIMIT :limit`,
		[]string{":prefix", ":lower", ":upper", ":limit"},
	).BindMap(map[string]interface{}{
		":prefix": prefix,
		":lower":  queryLower,
		":upper":  upperBound,
		":limit":  limit,
	})

	var results []dto.SearchedCommunity
	if err := q.SelectRelease(&results); err != nil {
		r.Log.Error("error searching public communities: ", "error", err)
		return nil, err
	}

	return results, nil
}

func (r *RepositoryMessenger) SearchCommunities(ctx context.Context, userID gocql.UUID, query string, limit int) ([]dto.SearchedCommunity, error) {
	queryLower := strings.ToLower(strings.TrimSpace(query))
	if len([]rune(queryLower)) < 2 {
		return []dto.SearchedCommunity{}, nil
	}

	seen := make(map[gocql.UUID]struct{})
	results := make([]dto.SearchedCommunity, 0, limit)

	userGroups, err := r.SelectGroup(ctx, userID)
	if err != nil {
		r.Log.Error("error selecting user groups for search: ", "error", err)
		return nil, err
	}
	for _, g := range userGroups {
		if !g.IsPublic && strings.Contains(strings.ToLower(g.Name), queryLower) {
			seen[g.ID] = struct{}{}
			results = append(results, dto.SearchedCommunity{
				ID:         g.ID,
				Type:       "group",
				Name:       g.Name,
				AvatarURLs: g.AvatarLinks,
				OwnerID:    g.OwnerID,
				CreatedAt:  g.CreatedAt,
			})
			if len(results) >= limit {
				return results, nil
			}
		}
	}

	userChannels, err := r.SelectChannels(ctx, userID)
	if err != nil {
		r.Log.Error("error selecting user channels for search: ", "error", err)
		return nil, err
	}
	for _, ch := range userChannels {
		if !ch.IsPublic && strings.Contains(strings.ToLower(ch.Name), queryLower) {
			seen[ch.ID] = struct{}{}
			results = append(results, dto.SearchedCommunity{
				ID:          ch.ID,
				Type:        "channel",
				Name:        ch.Name,
				Description: ch.Description,
				AvatarURLs:  ch.IconURLs,
				OwnerID:     ch.OwnerID,
				CreatedAt:   ch.CreatedAt,
			})
			if len(results) >= limit {
				return results, nil
			}
		}
	}

	remaining := limit - len(results)
	publicComms, err := r.SearchPublicCommunities(ctx, query, remaining)
	if err != nil {
		return nil, err
	}

	for _, pub := range publicComms {
		if _, exists := seen[pub.ID]; exists {
			continue
		}
		seen[pub.ID] = struct{}{}
		results = append(results, pub)
		if len(results) >= limit {
			break
		}
	}

	return results, nil
}
