import "@typespec/http";
import "@typespec/openapi";
import "@typespec/openapi3";

import "./models.tsp";
import "./auth.tsp";
import "./users.tsp";
import "./nodes.tsp";
import "./servers.tsp";
import "./players.tsp";
import "./groups.tsp";
import "./templates.tsp";
import "./tags.tsp";
import "./jobs.tsp";
import "./logs.tsp";
import "./health.tsp";
import "./backup.tsp";
import "./settings.tsp";
import "./notifications.tsp";
import "./metrics.tsp";
import "./schedules.tsp";
import "./system.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

/**
 * JSON REST API under /api. Generated from TypeSpec for documentation;
 * Go handlers are authoritative at runtime.
 */
@service(#{
  title: "Aelion Cloud REST API",
})
@server("http://localhost:8080", "Local development")
@info(#{
  version: "0.8.0-nightly",
  title: "Aelion Cloud REST API",
  contact: #{
    name: "Aelion Cloud",
    url: "https://github.com/Aelion-Solutions/aelion-cloud",
  },
  license: #{
    name: "AGPL-3.0-only",
    url: "https://www.gnu.org/licenses/agpl-3.0.en.html",
  },
})
namespace AelionCloud;

@route("/api")
namespace Api {}
