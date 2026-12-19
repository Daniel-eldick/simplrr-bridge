package api

// developPreview is the develop branch's stable Vercel preview, which talks to the PRACTICE
// database (simplrr-practice). Only a `-tags preview` build accepts it (origins_preview.go): the
// pre-release test Bridge an attended tester pairs before a production release. Release builds
// never accept it (pinned by origins_release_test.go).
const developPreview = "https://resto-ease-ordering-git-develop-daniel-eldicks-projects.vercel.app"
