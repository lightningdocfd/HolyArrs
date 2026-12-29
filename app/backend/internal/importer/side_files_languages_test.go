package importer_test

// Linking the subtitles module in hands the importer its real language list,
// so every side file test reads names as the app does.
import _ "github.com/HolyArrs/holyarrs/app/backend/internal/subtitles"
