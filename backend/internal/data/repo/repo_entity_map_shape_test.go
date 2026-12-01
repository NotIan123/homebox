package repo

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/sysadminsmedia/homebox/backend/internal/data/ent"
	"github.com/sysadminsmedia/homebox/backend/pkgs/floormap"
)

func TestEntityRepository_SetMapShape(t *testing.T) {
	ctx := context.Background()

	parentCreate := containerFactory()
	parentCreate.EntityTypeID = useContainerEntityType(t).ID
	parent, err := tRepos.Entities.Create(ctx, tGroup.ID, parentCreate)
	require.NoError(t, err)
	t.Cleanup(func() { _ = tRepos.Entities.Delete(ctx, parent.ID) })

	roomCreate := containerFactory()
	roomCreate.EntityTypeID = useContainerEntityType(t).ID
	roomCreate.ParentID = parent.ID
	room, err := tRepos.Entities.Create(ctx, tGroup.ID, roomCreate)
	require.NoError(t, err)
	t.Cleanup(func() { _ = tRepos.Entities.Delete(ctx, room.ID) })
	assert.Nil(t, room.MapShape)

	shape := &floormap.Shape{X: 0.1, Y: 0.2, W: 0.3, H: 0.4, Color: "#93c5fd"}
	require.NoError(t, tRepos.Entities.SetMapShape(ctx, tGroup.ID, room.ID, shape))

	// The shape shows up on the room itself and on the parent's children list.
	got, err := tRepos.Entities.GetOneByGroup(ctx, tGroup.ID, room.ID)
	require.NoError(t, err)
	require.NotNil(t, got.MapShape)
	assert.Equal(t, *shape, *got.MapShape)

	p, err := tRepos.Entities.GetOneByGroup(ctx, tGroup.ID, parent.ID)
	require.NoError(t, err)
	require.Len(t, p.Children, 1)
	require.NotNil(t, p.Children[0].MapShape)
	assert.InDelta(t, 0.3, p.Children[0].MapShape.W, 1e-9)

	// A normal update from the edit form must not wipe the shape.
	_, err = tRepos.Entities.UpdateByGroup(ctx, tGroup.ID, EntityUpdate{
		ID: room.ID, Name: "Renamed", ParentID: parent.ID, EntityTypeID: roomCreate.EntityTypeID, Quantity: 1,
	})
	require.NoError(t, err)
	got, err = tRepos.Entities.GetOneByGroup(ctx, tGroup.ID, room.ID)
	require.NoError(t, err)
	require.NotNil(t, got.MapShape)

	// Out-of-canvas shapes are rejected.
	err = tRepos.Entities.SetMapShape(ctx, tGroup.ID, room.ID, &floormap.Shape{X: 0.9, Y: 0, W: 0.5, H: 0.1})
	require.ErrorIs(t, err, floormap.ErrInvalidShape)

	// An L-shaped room keeps its corners and gets its bounding box filled in.
	lShape := &floormap.Shape{Points: []floormap.Point{
		{X: 0.1, Y: 0.1}, {X: 0.5, Y: 0.1}, {X: 0.5, Y: 0.3}, {X: 0.3, Y: 0.3}, {X: 0.3, Y: 0.6}, {X: 0.1, Y: 0.6},
	}}
	require.NoError(t, tRepos.Entities.SetMapShape(ctx, tGroup.ID, room.ID, lShape))
	got, err = tRepos.Entities.GetOneByGroup(ctx, tGroup.ID, room.ID)
	require.NoError(t, err)
	require.NotNil(t, got.MapShape)
	assert.Len(t, got.MapShape.Points, 6)
	assert.InDelta(t, 0.1, got.MapShape.X, 1e-9)
	assert.InDelta(t, 0.4, got.MapShape.W, 1e-9)
	assert.InDelta(t, 0.5, got.MapShape.H, 1e-9)

	// nil clears it.
	require.NoError(t, tRepos.Entities.SetMapShape(ctx, tGroup.ID, room.ID, nil))
	got, err = tRepos.Entities.GetOneByGroup(ctx, tGroup.ID, room.ID)
	require.NoError(t, err)
	assert.Nil(t, got.MapShape)

	// Another group's id is not found.
	err = tRepos.Entities.SetMapShape(ctx, uuid.New(), room.ID, shape)
	assert.True(t, ent.IsNotFound(err))
}

func TestEntityRepository_SetMapShape_KeepsFurnitureRealSize(t *testing.T) {
	ctx := context.Background()
	locType := useContainerEntityType(t).ID

	mk := func(name string, parent uuid.UUID) EntityOut {
		c := containerFactory()
		c.Name = name
		c.EntityTypeID = locType
		c.ParentID = parent
		out, err := tRepos.Entities.Create(ctx, tGroup.ID, c)
		require.NoError(t, err)
		t.Cleanup(func() { _ = tRepos.Entities.Delete(ctx, out.ID) })
		return out
	}
	floor := mk("Floor", uuid.Nil)
	room := mk("Room", floor.ID)
	sofa := mk("Sofa", room.ID)

	roomShape := floormap.Shape{X: 0.1, Y: 0.1, W: 0.3, H: 0.3}
	sofaShape := floormap.Shape{X: 0.2, Y: 0.5, W: 0.4, H: 0.2}
	require.NoError(t, tRepos.Entities.SetMapShape(ctx, tGroup.ID, room.ID, &roomShape))
	require.NoError(t, tRepos.Entities.SetMapShape(ctx, tGroup.ID, sofa.ID, &sofaShape))

	getShape := func(id uuid.UUID) floormap.Shape {
		out, err := tRepos.Entities.GetOneByGroup(ctx, tGroup.ID, id)
		require.NoError(t, err)
		require.NotNil(t, out.MapShape)
		return *out.MapShape
	}

	// Moving the room leaves the sofa's relative place alone (it moves with the room).
	moved := floormap.Shape{X: 0.2, Y: 0.2, W: 0.3, H: 0.3}
	require.NoError(t, tRepos.Entities.SetMapShape(ctx, tGroup.ID, room.ID, &moved))
	assert.InDelta(t, 0.2, getShape(sofa.ID).X, 1e-9)
	assert.InDelta(t, 0.4, getShape(sofa.ID).W, 1e-9)

	// Doubling the room's width halves the sofa's share, so its real width stays the same.
	wider := floormap.Shape{X: 0.2, Y: 0.2, W: 0.6, H: 0.3}
	require.NoError(t, tRepos.Entities.SetMapShape(ctx, tGroup.ID, room.ID, &wider))
	got := getShape(sofa.ID)
	assert.InDelta(t, 0.2, got.W, 1e-9)
	assert.InDelta(t, 0.1, got.X, 1e-9)
	assert.InDelta(t, 0.5, got.Y, 1e-9)
	assert.InDelta(t, 0.2, got.H, 1e-9)
}
