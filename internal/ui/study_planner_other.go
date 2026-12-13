//go:build (!android || !dottablet) && !tabletpreview

package ui

import "time"

type studyPlannerState struct{}

func (*App) studyPlannerRows(rows []setting) []setting { return rows }
func (*App) studyPlannerBlur(time.Time)                {}
func (*App) studyPlannerTick(C, bool)                  {}
func (*App) studyPlannerOpen() bool                    { return false }
func (*App) closeStudyPlanner()                        {}
