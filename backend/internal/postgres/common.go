package postgres

import contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"

func Offset(page int32, pageSize int32) int32 {
	return (page - 1) * pageSize
}

func optionalProblemLetter(ordinal *int32) *string {
	if ordinal == nil {
		return nil
	}
	letter := contestsmodel.ProblemLetter(int(*ordinal))
	return &letter
}
