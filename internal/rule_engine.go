package internal

import (
	"github.com/rs/zerolog/log"

	"github.com/soerenschneider/barnacle/internal/model"
)

type RuleEngine interface {
	PlanChanges(content *model.DirectoryContent) *model.PlannedChanges
	ApplyChanges(changes *model.PlannedChanges) error
}

type State interface {
	EvaluateState(union *model.DirectorySnapshot)
	Name() string
}

type MultipleMoviesInDir struct{}

func (m *MultipleMoviesInDir) EvaluateState(content *model.DirectorySnapshot) {
	mainContentType, percentage := content.Content.SizeInfo.GetMainType()
	if !content.Content.IsTopLevelDir && mainContentType == model.MediaTypeMovies &&
		len(content.Content.FilesByMediaType[model.MediaTypeMovies]) > 1 {
		log.Warn().Msgf("Multiple movies in dir %s (%f%%)", content.Content.Path, percentage)
	}
}
