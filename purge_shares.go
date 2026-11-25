package main

import (
	stderrors "errors"
	"fmt"
	"os"

	httptransport "github.com/go-openapi/runtime/client"
	"github.com/milselarch/zrok-startup-bot/tools"
	"github.com/openziti/zrok/v2/environment/env_core"
	"github.com/openziti/zrok/v2/rest_client_zrok/metadata"
	"github.com/openziti/zrok/v2/sdk/golang/sdk"
	"github.com/pkg/errors"
)

func DeleteAllShares(root env_core.Root) error {
	// Remove all share entries that are already registered for the environment
	// TODO: add a loading progress bar
	if !root.IsEnabled() {
		return errors.New("environment is not enabled")
	}
	zrok, err := root.Client()
	if err != nil {
		return err
	}
	env := root.Environment()
	auth := httptransport.APIKeyAuth("X-TOKEN", "header", env.AccountToken)

	params := metadata.NewGetEnvironmentDetailParams()
	params.EnvZID = env.ZitiIdentity
	resp, err := zrok.Metadata.GetEnvironmentDetail(params, auth)
	if err != nil {
		return errors.Wrap(err, "error getting environment detail")
	}

	shares := resp.Payload.Shares
	if len(shares) == 0 {
		_, _ = fmt.Fprintln(os.Stderr, "no existing shares to delete")
		return nil
	}

	// ... existing code ...
	bar := tools.NewProgressBar(os.Stderr, len(shares), "deleting stale shares")
	defer bar.Finish()

	var errs []error
	for _, shr := range resp.Payload.Shares {
		if err := sdk.DeleteShare(root, &sdk.Share{Token: shr.ShareToken}); err != nil {
			errs = append(errs, errors.Wrapf(err, "share %s", shr.ShareToken))
		}
		bar.Step()
	}

	if len(errs) > 0 {
		bar.SetLabel(fmt.Sprintf("%d deletion error(s)", len(errs)))
	}
	return stderrors.Join(errs...) // import stderrors "errors"
}
