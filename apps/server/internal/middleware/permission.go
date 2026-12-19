package middleware

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/recyclecatalog"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemauth "vogo/internal/service/system/auth"
	systemcredential "vogo/internal/service/system/credential"
	systemsession "vogo/internal/service/system/session"
)

type permissionRule struct {
	codes      []string
	createCode string
	updateCode string
}

var permissionRules = map[string]permissionRule{
	"GET /admin/member/oauth/health":              {codes: []string{"member:oauth-provider:list"}},
	"POST /admin/member/oauth/revoke/retry":       {codes: []string{"member:oauth-provider:manage"}},
	"GET /admin/member/oauth/providers":           {codes: []string{"member:oauth-provider:list"}},
	"POST /admin/member/oauth/providers/save":     {codes: []string{"member:oauth-provider:manage"}},
	"GET /admin/member/oauth/platform/apps":       {codes: []string{"platform:member-oauth-app:list"}},
	"POST /admin/member/oauth/platform/apps/save": {codes: []string{"platform:member-oauth-app:manage"}},
	"POST /admin/member/oauth/platform/grant":     {codes: []string{"platform:member-oauth-app:grant"}},
	"GET /admin/member/oauth/platform/available":  {codes: []string{"member:oauth-provider:list"}},
	"GET /admin/member/sms-login/config":          {codes: []string{"member:sms-login:view"}},
	"POST /admin/member/sms-login/config/save":    {codes: []string{"member:sms-login:manage"}},

	"GET /admin/deleted-data/list":                                {codes: []string{"agent-manager:ca:deleted:list", "agent-manager:certificate:deleted:list", "agent-manager:configuration:deleted:list", "agent-manager:enrollment:deleted:list", "agent-manager:environment:deleted:list", "agent-manager:node:deleted:list", "cms:article:deleted:list", "cms:doc:deleted:list", "cms:doc-category:deleted:list", "config-center:app:deleted:list", "config-center:cluster:deleted:list", "config-center:environment:deleted:list", "config-center:item:deleted:list", "config-center:link:deleted:list", "config-center:namespace:deleted:list", "dev:gen:deleted:list", "job-center:alert:deleted:list", "job-center:dependency:deleted:list", "job-center:job:deleted:list", "member:group:deleted:list", "member:level:deleted:list", "member:menu:deleted:list", "member:notice:deleted:list", "member:tenant-member:deleted:list", "monitor:alert-rule:deleted:list", "sms:template:deleted:list", "system:attachment:deleted:list", "system:cron:deleted:list", "system:dept:deleted:list", "system:dict-data:deleted:list", "system:dict-type:deleted:list", "system:menu:deleted:list", "system:notice:deleted:list", "system:post:deleted:list", "system:role:deleted:list", "system:user:deleted:list", "tenant:deleted:list", "tenant:contract:deleted:list", "tenant:invoice:deleted:list", "tenant:order:deleted:list", "tenant:package:deleted:list"}},
	"POST /admin/deleted-data/preview":                            {codes: []string{"agent-manager:ca:deleted:list", "agent-manager:certificate:deleted:list", "agent-manager:configuration:deleted:list", "agent-manager:enrollment:deleted:list", "agent-manager:environment:deleted:list", "agent-manager:node:deleted:list", "cms:article:deleted:list", "cms:doc:deleted:list", "cms:doc-category:deleted:list", "config-center:app:deleted:list", "config-center:cluster:deleted:list", "config-center:environment:deleted:list", "config-center:item:deleted:list", "config-center:link:deleted:list", "config-center:namespace:deleted:list", "dev:gen:deleted:list", "job-center:alert:deleted:list", "job-center:dependency:deleted:list", "job-center:job:deleted:list", "member:group:deleted:list", "member:level:deleted:list", "member:menu:deleted:list", "member:notice:deleted:list", "member:tenant-member:deleted:list", "monitor:alert-rule:deleted:list", "sms:template:deleted:list", "system:attachment:deleted:list", "system:cron:deleted:list", "system:dept:deleted:list", "system:dict-data:deleted:list", "system:dict-type:deleted:list", "system:menu:deleted:list", "system:notice:deleted:list", "system:post:deleted:list", "system:role:deleted:list", "system:user:deleted:list", "tenant:deleted:list", "tenant:contract:deleted:list", "tenant:invoice:deleted:list", "tenant:order:deleted:list", "tenant:package:deleted:list"}},
	"POST /admin/deleted-data/restore":                            {codes: []string{"agent-manager:ca:deleted:restore", "agent-manager:certificate:deleted:restore", "agent-manager:configuration:deleted:restore", "agent-manager:enrollment:deleted:restore", "agent-manager:environment:deleted:restore", "agent-manager:node:deleted:restore", "cms:article:deleted:restore", "cms:doc:deleted:restore", "cms:doc-category:deleted:restore", "config-center:app:deleted:restore", "config-center:cluster:deleted:restore", "config-center:environment:deleted:restore", "config-center:item:deleted:restore", "config-center:link:deleted:restore", "config-center:namespace:deleted:restore", "dev:gen:deleted:restore", "job-center:alert:deleted:restore", "job-center:dependency:deleted:restore", "job-center:job:deleted:restore", "member:group:deleted:restore", "member:level:deleted:restore", "member:menu:deleted:restore", "member:notice:deleted:restore", "member:tenant-member:deleted:restore", "monitor:alert-rule:deleted:restore", "sms:template:deleted:restore", "system:attachment:deleted:restore", "system:cron:deleted:restore", "system:dept:deleted:restore", "system:dict-data:deleted:restore", "system:dict-type:deleted:restore", "system:menu:deleted:restore", "system:notice:deleted:restore", "system:post:deleted:restore", "system:role:deleted:restore", "system:user:deleted:restore", "tenant:deleted:restore", "tenant:contract:deleted:restore", "tenant:invoice:deleted:restore", "tenant:order:deleted:restore", "tenant:package:deleted:restore"}},
	"POST /admin/deleted-data/purge":                              {codes: []string{"agent-manager:ca:deleted:purge", "agent-manager:certificate:deleted:purge", "agent-manager:configuration:deleted:purge", "agent-manager:enrollment:deleted:purge", "agent-manager:environment:deleted:purge", "agent-manager:node:deleted:purge", "cms:article:deleted:purge", "cms:doc:deleted:purge", "cms:doc-category:deleted:purge", "config-center:app:deleted:purge", "config-center:cluster:deleted:purge", "config-center:environment:deleted:purge", "config-center:item:deleted:purge", "config-center:link:deleted:purge", "config-center:namespace:deleted:purge", "dev:gen:deleted:purge", "job-center:alert:deleted:purge", "job-center:dependency:deleted:purge", "job-center:job:deleted:purge", "member:group:deleted:purge", "member:level:deleted:purge", "member:menu:deleted:purge", "member:notice:deleted:purge", "member:tenant-member:deleted:purge", "monitor:alert-rule:deleted:purge", "sms:template:deleted:purge", "system:attachment:deleted:purge", "system:cron:deleted:purge", "system:dept:deleted:purge", "system:dict-data:deleted:purge", "system:dict-type:deleted:purge", "system:menu:deleted:purge", "system:notice:deleted:purge", "system:post:deleted:purge", "system:role:deleted:purge", "system:user:deleted:purge", "tenant:deleted:purge", "tenant:contract:deleted:purge", "tenant:invoice:deleted:purge", "tenant:order:deleted:purge", "tenant:package:deleted:purge"}},
	"GET /admin/dashboard/stats":                                  {codes: []string{"dashboard:stats:view"}},
	"GET /admin/agent-manager/environments":                       {codes: []string{"agent-manager:environment:list"}},
	"GET /admin/agent-manager/environments/options":               {codes: []string{"agent-manager:environment:list", "agent-manager:node:list", "agent-manager:configuration:list", "agent-manager:configuration:manage", "agent-manager:configuration:package", "agent-manager:ca:manage", "agent-manager:diagnostic:list"}},
	"POST /admin/agent-manager/environments/save":                 {codes: []string{"agent-manager:environment:manage"}},
	"POST /admin/agent-manager/environments/status":               {codes: []string{"agent-manager:environment:manage"}},
	"POST /admin/agent-manager/environments/delete":               {codes: []string{"agent-manager:environment:manage"}},
	"GET /admin/agent-manager/nodes":                              {codes: []string{"agent-manager:node:list", "agent-manager:diagnostic:list"}},
	"POST /admin/agent-manager/nodes/approve":                     {codes: []string{"agent-manager:node:approve"}},
	"POST /admin/agent-manager/nodes/status":                      {codes: []string{"agent-manager:node:status"}},
	"POST /admin/agent-manager/nodes/drain":                       {codes: []string{"agent-manager:node:drain"}},
	"POST /admin/agent-manager/nodes/delete":                      {codes: []string{"agent-manager:node:delete"}},
	"GET /admin/agent-manager/configurations":                     {codes: []string{"agent-manager:configuration:list", "agent-manager:configuration:manage", "agent-manager:configuration:package"}},
	"POST /admin/agent-manager/configurations/save":               {codes: []string{"agent-manager:configuration:manage"}},
	"POST /admin/agent-manager/configurations/status":             {codes: []string{"agent-manager:configuration:manage"}},
	"POST /admin/agent-manager/configurations/package":            {codes: []string{"agent-manager:configuration:package"}},
	"GET /admin/agent-manager/configurations/package-readiness":   {codes: []string{"agent-manager:configuration:package"}},
	"GET /admin/agent-manager/certificate-authorities":            {codes: []string{"agent-manager:configuration:list", "agent-manager:configuration:manage", "agent-manager:ca:manage"}},
	"POST /admin/agent-manager/certificate-authorities/save":      {codes: []string{"agent-manager:ca:manage"}},
	"POST /admin/agent-manager/certificate-authorities/status":    {codes: []string{"agent-manager:ca:manage"}},
	"POST /admin/agent-manager/certificate-authorities/delete":    {codes: []string{"agent-manager:ca:manage"}},
	"GET /admin/agent-manager/diagnostics":                        {codes: []string{"agent-manager:diagnostic:list"}},
	"GET /admin/agent-manager/profiling/targets":                  {codes: []string{"agent-manager:profiling:collect"}},
	"GET /admin/agent-manager/profiling/list":                     {codes: []string{"agent-manager:profiling:list"}},
	"GET /admin/agent-manager/profiling/analysis":                 {codes: []string{"agent-manager:profiling:list"}},
	"GET /admin/agent-manager/profiling/download":                 {codes: []string{"agent-manager:profiling:list"}},
	"POST /admin/agent-manager/profiling/collect":                 {codes: []string{"agent-manager:profiling:collect"}},
	"POST /admin/agent-manager/profiling/delete":                  {codes: []string{"agent-manager:profiling:delete"}},
	"GET /admin/agent-manager/connections":                        {codes: []string{"agent-manager:connection:list"}},
	"GET /admin/platform/agent-manager/tenants/options":           {codes: []string{"agent-manager:environment:list", "agent-manager:environment:manage"}},
	"GET /admin/platform/agent-manager/environments":              {codes: []string{"agent-manager:environment:list"}},
	"POST /admin/platform/agent-manager/environments/save":        {codes: []string{"agent-manager:environment:manage"}},
	"POST /admin/platform/agent-manager/environments/status":      {codes: []string{"agent-manager:environment:manage"}},
	"POST /admin/platform/agent-manager/environments/delete":      {codes: []string{"agent-manager:environment:manage"}},
	"GET /admin/platform/agent-manager/gateway-certificate":       {codes: []string{"agent-manager:configuration:manage"}},
	"POST /admin/platform/agent-manager/gateway-certificate/save": {codes: []string{"agent-manager:configuration:manage"}},

	"GET /admin/user/list":                     {codes: []string{"system:user:list"}},
	"POST /admin/user/edit":                    {createCode: "system:user:add", updateCode: "system:user:edit"},
	"POST /admin/user/delete":                  {codes: []string{"system:user:delete"}},
	"POST /admin/user/status":                  {codes: []string{"system:user:edit"}},
	"POST /admin/user/dept":                    {codes: []string{"system:user:edit"}},
	"POST /admin/user/reset-password":          {codes: []string{"system:user:resetPwd"}},
	"POST /admin/user/password-change-request": {codes: []string{"system:user:forcePasswordChange"}},
	"POST /admin/user/lock":                    {codes: []string{"system:user:lock"}},
	"POST /admin/user/unlock":                  {codes: []string{"system:user:unlock"}},
	// 恢复时自动改名标记为已处理只清掉账号上的标记，沿用编辑用户的权限码。
	"POST /admin/user/restore-rename-handled": {codes: []string{"system:user:edit"}},
	"GET /admin/user/security":                {codes: []string{"system:user:security"}},
	"POST /admin/user/security":               {codes: []string{"system:user:policy", "system:user:device", "system:user:delivery", "system:user:lock", "system:user:unlock", "system:user:resetMfa", "monitor:online:kick"}},
	"POST /admin/user/mfa/reset":              {codes: []string{"system:user:resetMfa"}},
	"POST /admin/user/import":                 {codes: []string{"system:user:import"}},

	"POST /admin/role/scope-preview":                    {codes: []string{"system:role:list", "system:role:edit", "system:role:add"}},
	"GET /admin/flow-center/definitions":                {codes: []string{"flow:definition:list", "flow:start"}},
	"GET /admin/flow-center/definitions/detail":         {codes: []string{"flow:definition:list", "flow:start"}},
	"POST /admin/flow-center/definitions/save":          {codes: []string{"flow:definition:manage"}},
	"POST /admin/flow-center/definitions/publish":       {codes: []string{"flow:definition:publish"}},
	"GET /admin/flow-center/options":                    {codes: []string{"flow:definition:list", "flow:definition:manage", "flow:task:handle", "flow:instance:manage"}},
	"GET /admin/flow-center/instances":                  {codes: []string{"flow:task:list", "flow:instance:list", "flow:instance:manage", "flow:start"}},
	"GET /admin/flow-center/instances/detail":           {codes: []string{"flow:task:list", "flow:instance:list", "flow:instance:manage", "flow:start"}},
	"POST /admin/flow-center/instances/start":           {codes: []string{"flow:start"}},
	"POST /admin/flow-center/instances/action":          {codes: []string{"flow:task:handle", "flow:start", "flow:instance:manage"}},
	"GET /admin/flow-center/delegation":                 {codes: []string{"flow:task:handle"}},
	"POST /admin/flow-center/delegation/save":           {codes: []string{"flow:task:handle"}},
	"GET /admin/flow-center/health":                     {codes: []string{"flow:health"}},
	"POST /admin/notification-center/channels/simulate": {codes: []string{"notification:channel:manage"}},
	"GET /admin/notification-center/templates":          {codes: []string{"notification:template:list", "notification:send"}},
	"POST /admin/notification-center/templates/status":  {codes: []string{"notification:template:manage"}},
	"POST /admin/notification-center/templates/save":    {codes: []string{"notification:template:manage"}},
	"POST /admin/notification-center/templates/preview": {codes: []string{"notification:template:list", "notification:send"}},
	"GET /admin/notification-center/channel-options":    {codes: []string{"notification:send"}},
	"GET /admin/notification-center/channels":           {codes: []string{"notification:channel:list"}},
	"POST /admin/notification-center/channels/save":     {codes: []string{"notification:channel:manage"}},
	"GET /admin/notification-center/deliveries":         {codes: []string{"notification:delivery:list"}},
	"POST /admin/notification-center/deliveries/retry":  {codes: []string{"notification:delivery:retry"}},
	"GET /admin/notification-center/sms-templates":      {codes: []string{"notification:send"}},
	"GET /admin/identity-source/list":                   {codes: []string{"system:identity-source:list"}},
	"GET /admin/identity-source/metadata":               {codes: []string{"system:identity-source:list"}},
	"GET /admin/identity-source/detail":                 {codes: []string{"system:identity-source:list"}},
	"POST /admin/identity-source/save":                  {codes: []string{"system:identity-source:manage"}},
	"POST /admin/identity-source/delete":                {codes: []string{"system:identity-source:manage"}},
	"POST /admin/identity-source/status":                {codes: []string{"system:identity-source:manage"}},
	"POST /admin/identity-source/test":                  {codes: []string{"system:identity-source:test"}},
	"POST /admin/identity-source/preview":               {codes: []string{"system:identity-source:sync"}},
	"POST /admin/identity-source/apply":                 {codes: []string{"system:identity-source:sync"}},
	"GET /admin/dept/members":                           {codes: []string{"system:dept:members"}},
	"GET /admin/identity-source/organization-units":     {codes: []string{"system:identity-source:list"}},
	"POST /admin/dept/member-primary":                   {codes: []string{"system:dept:member-edit"}},
	"POST /admin/dept/member-associate":                 {codes: []string{"system:dept:member-edit"}},
	"GET /admin/identity-source/accounts":               {codes: []string{"system:identity-source:list"}},
	"POST /admin/identity-source/bind":                  {codes: []string{"system:identity-source:bind"}},
	"POST /admin/identity-source/revoke":                {codes: []string{"system:identity-source:bind"}},
	"GET /admin/identity-source/runs":                   {codes: []string{"system:identity-source:list"}},
	"GET /admin/identity-source/items":                  {codes: []string{"system:identity-source:list"}},
	"GET /admin/open-api/apis":                          {codes: []string{"open-api:api:list"}},
	"GET /admin/open-api/options":                       {codes: []string{"open-api:api:manage", "open-api:token:manage"}},
	"POST /admin/open-api/apis/save":                    {codes: []string{"open-api:api:manage"}},
	"POST /admin/open-api/apis/delete":                  {codes: []string{"open-api:api:manage"}},
	"GET /admin/open-api/tokens":                        {codes: []string{"open-api:token:list"}},
	"POST /admin/open-api/tokens/save":                  {codes: []string{"open-api:token:manage"}},
	"POST /admin/open-api/tokens/rotate":                {codes: []string{"open-api:token:manage"}},
	"POST /admin/open-api/tokens/delete":                {codes: []string{"open-api:token:manage"}},
	"GET /admin/role/workspace":                         {codes: []string{"system:role:list", "system:role:edit", "system:role:add"}},
	"POST /admin/role/permissions":                      {createCode: "system:role:add", updateCode: "system:role:edit"},
	"GET /admin/role/list":                              {codes: []string{"system:role:list"}},
	"POST /admin/role/delete":                           {codes: []string{"system:role:delete"}},
	"POST /admin/role/status":                           {codes: []string{"system:role:edit"}},
	"POST /admin/role/members/add":                      {codes: []string{"system:role:edit"}},
	"POST /admin/role/members/remove":                   {codes: []string{"system:role:edit"}},

	"GET /admin/menu/list":    {codes: []string{"system:menu:list"}},
	"POST /admin/menu/edit":   {createCode: "system:menu:add", updateCode: "system:menu:edit"},
	"POST /admin/menu/delete": {codes: []string{"system:menu:delete"}},
	"POST /admin/menu/status": {codes: []string{"system:menu:edit"}},
	"POST /admin/menu/sort":   {codes: []string{"system:menu:edit"}},

	"GET /admin/dept/list":    {codes: []string{"system:dept:list"}},
	"POST /admin/dept/sort":   {codes: []string{"system:dept:edit"}},
	"POST /admin/dept/edit":   {createCode: "system:dept:add", updateCode: "system:dept:edit"},
	"POST /admin/dept/delete": {codes: []string{"system:dept:delete"}},
	"POST /admin/dept/status": {codes: []string{"system:dept:edit"}},

	"GET /admin/gallery/list":    {codes: []string{"system:gallery:list"}},
	"POST /admin/gallery/create": {codes: []string{"system:gallery:add"}},
	"POST /admin/gallery/update": {codes: []string{"system:gallery:edit"}},
	"POST /admin/gallery/delete": {codes: []string{"system:gallery:delete"}},

	"GET /admin/post/list":    {codes: []string{"system:post:list"}},
	"POST /admin/post/edit":   {createCode: "system:post:add", updateCode: "system:post:edit"},
	"POST /admin/post/delete": {codes: []string{"system:post:delete"}},
	"POST /admin/post/status": {codes: []string{"system:post:edit"}},

	"GET /admin/dict-type/list":    {codes: []string{"system:dict-type:list"}},
	"POST /admin/dict-type/edit":   {createCode: "system:dict-type:add", updateCode: "system:dict-type:edit"},
	"POST /admin/dict-type/delete": {codes: []string{"system:dict-type:delete"}},
	"POST /admin/dict-type/status": {codes: []string{"system:dict-type:edit"}},
	"POST /admin/dict-type/export": {codes: []string{"system:dict-type:export"}},
	"POST /admin/dict-type/import": {codes: []string{"system:dict-type:import"}},

	"GET /admin/dict-data/list":    {codes: []string{"system:dict-data:list"}},
	"POST /admin/dict-data/edit":   {createCode: "system:dict-data:add", updateCode: "system:dict-data:edit"},
	"POST /admin/dict-data/delete": {codes: []string{"system:dict-data:delete"}},
	"POST /admin/dict-data/status": {codes: []string{"system:dict-data:edit"}},

	"GET /admin/subscription/overview":      {codes: []string{"system:subscription:view"}},
	"GET /admin/subscription/order/list":    {codes: []string{"system:subscription:view"}},
	"POST /admin/subscription/renew":        {codes: []string{"system:subscription:renew"}},
	"POST /admin/subscription/order/cancel": {codes: []string{"system:subscription:cancel"}},
	"GET /admin/data-export/list":           {codes: []string{"system:data-export:list"}},
	"POST /admin/data-export/create":        {codes: []string{"system:data-export:create"}},
	"GET /admin/data-export/download":       {codes: []string{"system:data-export:download"}},
	"GET /admin/config/settings":            {codes: []string{"system:config:list"}},
	"POST /admin/config/settings":           {codes: []string{"system:config:edit"}},
	"GET /admin/config/changes":             {codes: []string{"system:config:list"}},

	"GET /admin/config-center/apps":                    {codes: []string{"config-center:app:list"}},
	"POST /admin/config-center/apps/save":              {codes: []string{"config-center:app:manage"}},
	"POST /admin/config-center/apps/delete":            {codes: []string{"config-center:app:manage"}},
	"POST /admin/config-center/apps/status":            {codes: []string{"config-center:app:manage"}},
	"GET /admin/config-center/environments":            {codes: []string{"config-center:app:list"}},
	"POST /admin/config-center/environments/save":      {codes: []string{"config-center:namespace:manage"}},
	"POST /admin/config-center/environments/delete":    {codes: []string{"config-center:namespace:manage"}},
	"GET /admin/config-center/clusters":                {codes: []string{"config-center:app:list"}},
	"POST /admin/config-center/clusters/save":          {codes: []string{"config-center:namespace:manage"}},
	"POST /admin/config-center/clusters/delete":        {codes: []string{"config-center:namespace:manage"}},
	"GET /admin/config-center/namespaces":              {codes: []string{"config-center:item:list"}},
	"POST /admin/config-center/namespaces/save":        {codes: []string{"config-center:namespace:manage"}},
	"POST /admin/config-center/namespaces/delete":      {codes: []string{"config-center:namespace:manage"}},
	"GET /admin/config-center/namespace-links":         {codes: []string{"config-center:shared:manage"}},
	"GET /admin/config-center/public-namespaces":       {codes: []string{"config-center:shared:manage"}},
	"POST /admin/config-center/namespace-links/save":   {codes: []string{"config-center:shared:manage"}},
	"POST /admin/config-center/namespace-links/delete": {codes: []string{"config-center:shared:manage"}},
	"GET /admin/config-center/items":                   {codes: []string{"config-center:item:list"}},
	"POST /admin/config-center/items/save":             {codes: []string{"config-center:item:edit"}},
	"POST /admin/config-center/items/delete":           {codes: []string{"config-center:item:edit"}},
	"POST /admin/config-center/items/status":           {codes: []string{"config-center:item:edit"}},
	"GET /admin/config-center/items/sync-targets":      {codes: []string{"config-center:item:edit"}},
	"POST /admin/config-center/items/sync":             {codes: []string{"config-center:item:edit"}},
	"POST /admin/config-center/items/import":           {codes: []string{"config-center:item:import-export"}},
	"GET /admin/config-center/items/export":            {codes: []string{"config-center:item:import-export"}},
	"GET /admin/config-center/search":                  {codes: []string{"config-center:search"}},
	"GET /admin/config-center/releases":                {codes: []string{"config-center:release:list"}},
	"GET /admin/config-center/releases/detail":         {codes: []string{"config-center:release:list"}},
	"POST /admin/config-center/releases/publish":       {codes: []string{"config-center:release:publish"}},
	"POST /admin/config-center/releases/review":        {codes: []string{"config-center:release:review"}},
	"POST /admin/config-center/releases/rollback":      {codes: []string{"config-center:release:rollback"}},
	"POST /admin/config-center/releases/gray/stop":     {codes: []string{"config-center:release:gray"}},
	"GET /admin/config-center/instances":               {codes: []string{"config-center:instance:list"}},

	"GET /admin/job-center/overview":                     {codes: []string{"job-center:overview:view"}},
	"GET /admin/job-center/environments/options":         {codes: []string{"job-center:configuration:list", "job-center:job:list", "job-center:job:add", "job-center:job:edit"}},
	"GET /admin/job-center/environments/scripts":         {codes: []string{"job-center:job:add", "job-center:job:edit"}},
	"GET /admin/job-center/agent-configurations":         {codes: []string{"job-center:configuration:list"}},
	"POST /admin/job-center/agent-configurations/save":   {codes: []string{"job-center:configuration:manage"}},
	"POST /admin/job-center/agent-configurations/status": {codes: []string{"job-center:configuration:manage"}},
	"GET /admin/job-center/jobs":                         {codes: []string{"job-center:job:list"}},
	"GET /admin/job-center/jobs/options":                 {codes: []string{"job-center:job:list", "job-center:execution:list", "job-center:alert:list"}},
	"GET /admin/job-center/jobs/detail":                  {codes: []string{"job-center:job:edit"}},
	"POST /admin/job-center/jobs/save":                   {createCode: "job-center:job:add", updateCode: "job-center:job:edit"},
	"POST /admin/job-center/jobs/delete":                 {codes: []string{"job-center:job:delete"}},
	"POST /admin/job-center/jobs/status":                 {codes: []string{"job-center:job:edit"}},
	"POST /admin/job-center/jobs/trigger":                {codes: []string{"job-center:job:trigger"}},
	"GET /admin/job-center/executions":                   {codes: []string{"job-center:execution:list"}},
	"GET /admin/job-center/executions/detail":            {codes: []string{"job-center:execution:list"}},
	"GET /admin/job-center/executions/shard-attempts":    {codes: []string{"job-center:execution:list"}},
	"GET /admin/job-center/executions/shard-result":      {codes: []string{"job-center:execution:list"}},
	"GET /admin/job-center/executions/logs":              {codes: []string{"job-center:execution:list"}},
	"POST /admin/job-center/executions/cancel":           {codes: []string{"job-center:execution:cancel"}},
	"POST /admin/job-center/executions/retry":            {codes: []string{"job-center:execution:retry"}},
	"GET /admin/job-center/alert-rules":                  {codes: []string{"job-center:alert:list"}},
	"POST /admin/job-center/alert-rules/save":            {codes: []string{"job-center:alert:manage"}},
	"POST /admin/job-center/alert-rules/delete":          {codes: []string{"job-center:alert:manage"}},
	"POST /admin/job-center/alert-rules/status":          {codes: []string{"job-center:alert:manage"}},
	"GET /admin/job-center/alert-events":                 {codes: []string{"job-center:alert:list"}},
	"POST /admin/job-center/alert-events/retry":          {codes: []string{"job-center:alert:manage"}},
	"POST /admin/job-center/alert-events/cancel":         {codes: []string{"job-center:alert:manage"}},

	"GET /admin/attachment/list":                          {codes: []string{"system:attachment:list"}},
	"GET /admin/attachment/usage":                         {codes: []string{"system:attachment:list"}},
	"GET /admin/attachment/sign-url":                      {codes: []string{"system:attachment:list"}},
	"GET /admin/attachment/references":                    {codes: []string{"system:attachment:list"}},
	"GET /admin/attachment/download":                      {codes: []string{"system:attachment:list"}},
	"GET /admin/server-center/nodes":                      {codes: []string{"server-center:node:list"}},
	"POST /admin/server-center/nodes/sync-master-keys":    {codes: []string{"server-center:node:sync-master-key"}},
	"GET /admin/server-center/encryption/status":          {codes: []string{"server-center:encryption:list"}},
	"POST /admin/server-center/encryption/save":           {codes: []string{"server-center:encryption:manage"}},
	"POST /admin/server-center/encryption/local-key":      {codes: []string{"server-center:encryption:manage"}},
	"POST /admin/server-center/encryption/rewrap":         {codes: []string{"server-center:encryption:manage"}},
	"POST /admin/server-center/encryption/history-remove": {codes: []string{"server-center:encryption:manage"}},
	"GET /admin/storage-config/list":                      {codes: []string{"system:storage-config:list"}},
	"POST /admin/storage-config/edit":                     {codes: []string{"system:storage-config:edit"}},
	"POST /admin/storage-config/default":                  {codes: []string{"system:storage-config:edit"}},
	"POST /admin/storage-config/delete":                   {codes: []string{"system:storage-config:delete"}},
	"POST /admin/storage-config/test":                     {codes: []string{"system:storage-config:test"}},
	"GET /admin/storage-config/usage":                     {codes: []string{"system:storage-config:list"}},
	"GET /admin/storage-config/migrations":                {codes: []string{"system:storage-config:list"}},
	"POST /admin/storage-config/migrate":                  {codes: []string{"system:storage-config:migrate"}},
	"POST /admin/storage-config/migrations/stop":          {codes: []string{"system:storage-config:migrate"}},
	"POST /admin/attachment/upload":                       {codes: []string{"system:attachment:upload"}},
	"POST /admin/attachment/chunk/begin":                  {codes: []string{"system:attachment:upload"}},
	"POST /admin/attachment/chunk/upload":                 {codes: []string{"system:attachment:upload"}},
	"POST /admin/attachment/chunk/merge":                  {codes: []string{"system:attachment:upload"}},
	"GET /admin/attachment/chunk/progress":                {codes: []string{"system:attachment:upload"}},
	"POST /admin/attachment/chunk/cancel":                 {codes: []string{"system:attachment:upload"}},
	"POST /admin/attachment/delete":                       {codes: []string{"system:attachment:delete"}},
	"POST /admin/attachment/rename":                       {codes: []string{"system:attachment:rename"}},

	"GET /admin/cron/list":    {codes: []string{"system:cron:list"}},
	"POST /admin/cron/edit":   {createCode: "system:cron:add", updateCode: "system:cron:edit"},
	"POST /admin/cron/delete": {codes: []string{"system:cron:delete"}},
	"POST /admin/cron/status": {codes: []string{"system:cron:edit"}},
	"POST /admin/cron/run":    {codes: []string{"system:cron:run"}},

	"GET /admin/notice/list":    {codes: []string{"system:notice:list"}},
	"POST /admin/notice/edit":   {createCode: "system:notice:add", updateCode: "system:notice:edit"},
	"POST /admin/notice/delete": {codes: []string{"system:notice:delete"}},
	"POST /admin/notice/status": {codes: []string{"system:notice:status"}},

	"GET /admin/member/list":               {codes: []string{"member:tenant-member:list"}},
	"POST /admin/member/edit":              {createCode: "member:tenant-member:add", updateCode: "member:tenant-member:edit"},
	"POST /admin/member/avatar/upload":     {codes: []string{"member:tenant-member:add", "member:tenant-member:edit"}},
	"POST /admin/member/delete":            {codes: []string{"member:tenant-member:delete"}},
	"POST /admin/member/status":            {codes: []string{"member:tenant-member:edit"}},
	"POST /admin/member/reset-password":    {codes: []string{"member:tenant-member:reset-password"}},
	"GET /admin/member/security":           {codes: []string{"member:tenant-member:security"}},
	"POST /admin/member/security":          {codes: []string{"member:tenant-member:policy", "member:tenant-member:device", "member:tenant-member:delivery", "member:tenant-member:lock", "member:tenant-member:unlock", "member:tenant-member:reset-mfa", "member:tenant-member:force-password-change", "member:tenant-member:kick"}},
	"POST /admin/member/reset-mfa":         {codes: []string{"member:tenant-member:reset-mfa"}},
	"POST /admin/member/import":            {codes: []string{"member:tenant-member:import"}},
	"POST /admin/member/points/adjust":     {codes: []string{"member:tenant-member:points"}},
	"GET /admin/member/level/list":         {codes: []string{"member:level:list", "member:tenant-member:list", "member:tenant-member:add", "member:tenant-member:edit"}},
	"POST /admin/member/level/edit":        {createCode: "member:level:add", updateCode: "member:level:edit"},
	"POST /admin/member/level/delete":      {codes: []string{"member:level:delete"}},
	"POST /admin/member/level/status":      {codes: []string{"member:level:edit"}},
	"GET /admin/member/points-log/list":    {codes: []string{"member:points-log:list"}},
	"GET /admin/member/login-log/list":     {codes: []string{"member:login-log:list"}},
	"POST /admin/member/group/set-members": {codes: []string{"member:group:edit"}},
	"GET /admin/member/group/list":         {codes: []string{"member:group:list"}},
	"POST /admin/member/group/save":        {createCode: "member:group:add", updateCode: "member:group:edit"},
	"POST /admin/member/group/delete":      {codes: []string{"member:group:delete"}},
	"POST /admin/member/group/status":      {codes: []string{"member:group:edit"}},
	"GET /admin/member/menu/list":          {codes: []string{"member:menu:list"}},
	"POST /admin/member/menu/sort":         {codes: []string{"member:menu:manage"}},
	"POST /admin/member/menu/save":         {codes: []string{"member:menu:manage"}},
	"POST /admin/member/menu/delete":       {codes: []string{"member:menu:manage"}},
	"POST /admin/member/menu/status":       {codes: []string{"member:menu:manage"}},
	"POST /admin/member/balance/adjust":    {codes: []string{"member:balance:adjust"}},
	"GET /admin/member/balance-log/list":   {codes: []string{"member:balance:list"}},
	"GET /admin/member/checkin/list":       {codes: []string{"member:checkin:list"}},
	"GET /admin/member/notice/list":        {codes: []string{"member:notice:list"}},
	"POST /admin/member/notice/save":       {createCode: "member:notice:add", updateCode: "member:notice:edit"},
	"POST /admin/member/notice/delete":     {codes: []string{"member:notice:delete"}},
	"POST /admin/member/notice/status":     {codes: []string{"member:notice:publish"}},
	"GET /admin/member/notice/recipients":  {codes: []string{"member:notice:list"}},

	"GET /admin/cms/article/list":         {codes: []string{"cms:article:list"}},
	"POST /admin/cms/article/edit":        {createCode: "cms:article:add", updateCode: "cms:article:edit"},
	"POST /admin/cms/article/delete":      {codes: []string{"cms:article:delete"}},
	"POST /admin/cms/article/status":      {codes: []string{"cms:article:edit"}},
	"GET /admin/cms/site":                 {codes: []string{"cms:site:view"}},
	"POST /admin/cms/site/appearance":     {codes: []string{"cms:site:edit"}},
	"POST /admin/cms/site/seo":            {codes: []string{"cms:site:edit"}},
	"POST /admin/cms/site/section":        {codes: []string{"cms:site:edit"}},
	"GET /admin/cms/doc/category/list":    {codes: []string{"cms:doc:list"}},
	"POST /admin/cms/doc/category/save":   {createCode: "cms:doc:add", updateCode: "cms:doc:edit"},
	"POST /admin/cms/doc/category/delete": {codes: []string{"cms:doc:delete"}},
	"POST /admin/cms/doc/category/status": {codes: []string{"cms:doc:edit"}},
	"GET /admin/cms/doc/list":             {codes: []string{"cms:doc:list"}},
	"POST /admin/cms/doc/save":            {createCode: "cms:doc:add", updateCode: "cms:doc:edit"},
	"POST /admin/cms/doc/delete":          {codes: []string{"cms:doc:delete"}},
	"POST /admin/cms/doc/status":          {codes: []string{"cms:doc:publish"}},

	"GET /admin/cron/log/list":     {codes: []string{"system:cron:log-list"}},
	"GET /admin/cron/log/detail":   {codes: []string{"system:cron:log-list"}},
	"POST /admin/cron/log/retry":   {codes: []string{"system:cron:log-retry"}},
	"POST /admin/cron/log/confirm": {codes: []string{"system:cron:log-retry"}},
	"GET /admin/cron/handlers":     {codes: []string{"system:cron:list"}},
	"GET /admin/cron/preview":      {codes: []string{"system:cron:list"}},

	"GET /admin/oper-log/list":    {codes: []string{"monitor:oper-log:list"}},
	"GET /admin/oper-log/modules": {codes: []string{"monitor:oper-log:list"}},
	// 租户详情的「最近操作」是操作日志里操作对象含这个租户的记录。
	"GET /admin/oper-log/tenant-activities":           {codes: []string{"monitor:oper-log:list"}},
	"GET /admin/log-forward/list":                     {codes: []string{"monitor:log-forward:list"}},
	"GET /admin/profiling/targets":                    {codes: []string{"monitor:profiling:collect"}},
	"GET /admin/profiling/list":                       {codes: []string{"monitor:profiling:list"}},
	"GET /admin/profiling/analysis":                   {codes: []string{"monitor:profiling:list"}},
	"GET /admin/profiling/download":                   {codes: []string{"monitor:profiling:list"}},
	"POST /admin/profiling/collect":                   {codes: []string{"monitor:profiling:collect"}},
	"POST /admin/profiling/delete":                    {codes: []string{"monitor:profiling:delete"}},
	"GET /admin/log-forward/backlog":                  {codes: []string{"monitor:log-forward:list"}},
	"GET /admin/log-forward/notices":                  {codes: []string{"monitor:log-forward:list"}},
	"POST /admin/log-forward/save":                    {codes: []string{"monitor:log-forward:manage"}},
	"POST /admin/log-forward/status":                  {codes: []string{"monitor:log-forward:manage"}},
	"POST /admin/log-forward/delete":                  {codes: []string{"monitor:log-forward:manage"}},
	"POST /admin/log-forward/test":                    {codes: []string{"monitor:log-forward:manage"}},
	"POST /admin/log-forward/resend":                  {codes: []string{"monitor:log-forward:manage"}},
	"GET /admin/login-log/list":                       {codes: []string{"monitor:login-log:list"}},
	"GET /admin/online/list":                          {codes: []string{"monitor:online:list"}},
	"POST /admin/online/kick":                         {codes: []string{"monitor:online:kick"}},
	"GET /admin/monitor/info":                         {codes: []string{"monitor:server:view"}},
	"GET /admin/monitor/overview":                     {codes: []string{"monitor:overview:view"}},
	"GET /admin/monitor/requests/trend":               {codes: []string{"monitor:request:view"}},
	"GET /admin/monitor/requests/modules":             {codes: []string{"monitor:request:view"}},
	"GET /admin/monitor/requests/slow":                {codes: []string{"monitor:request:view"}},
	"GET /admin/monitor/hosts/trend":                  {codes: []string{"monitor:overview:view"}},
	"GET /admin/monitor/alert-rules/list":             {codes: []string{"monitor:alert-rule:list"}},
	"POST /admin/monitor/alert-rules/save":            {codes: []string{"monitor:alert-rule:manage"}},
	"POST /admin/monitor/alert-rules/delete":          {codes: []string{"monitor:alert-rule:manage"}},
	"POST /admin/monitor/alert-rules/status":          {codes: []string{"monitor:alert-rule:manage"}},
	"POST /admin/monitor/alert-rules/silence":         {codes: []string{"monitor:alert:silence"}},
	"POST /admin/monitor/alert-rules/test-channel":    {codes: []string{"monitor:alert-rule:manage"}},
	"GET /admin/monitor/alert-incidents/list":         {codes: []string{"monitor:alert:list"}},
	"GET /admin/monitor/alert-incidents/detail":       {codes: []string{"monitor:alert:list"}},
	"POST /admin/monitor/alert-incidents/acknowledge": {codes: []string{"monitor:alert:acknowledge"}},
	"POST /admin/monitor/alert-incidents/resolve":     {codes: []string{"monitor:alert:resolve"}},

	"GET /admin/sms/template/list":    {codes: []string{"sms:template:list"}},
	"POST /admin/sms/template/save":   {codes: []string{"sms:template:manage"}},
	"POST /admin/sms/template/delete": {codes: []string{"sms:template:manage"}},
	"POST /admin/sms/template/status": {codes: []string{"sms:template:manage"}},
	"POST /admin/sms/preview":         {codes: []string{"sms:template:list", "sms:send"}},
	"POST /admin/sms/send":            {codes: []string{"sms:send"}},
	"GET /admin/sms/log/list":         {codes: []string{"sms:log:list"}},

	"POST /admin/export-task/preview": {codes: []string{"system:export:create"}},
	"POST /admin/export-task/create":  {codes: []string{"system:export:create"}},
	"GET /admin/export-task/list":     {codes: []string{"system:export:list"}},
	"GET /admin/export-task/detail":   {codes: []string{"system:export:list"}},
	"POST /admin/export-task/cancel":  {codes: []string{"system:export:cancel"}},
	"POST /admin/export-task/retry":   {codes: []string{"system:export:retry"}},
	"GET /admin/export-task/download": {codes: []string{"system:export:download"}},
	"GET /admin/queue/overview":       {codes: []string{"system:queue:list"}},
	"GET /admin/queue/list":           {codes: []string{"system:queue:list"}},
	"POST /admin/queue/retry":         {codes: []string{"system:queue:retry"}},
	"POST /admin/queue/cancel":        {codes: []string{"system:queue:cancel"}},

	"GET /admin/platform/gen/table/list":    {codes: []string{"dev:gen:list"}},
	"GET /admin/platform/gen/column/list":   {codes: []string{"dev:gen:list"}},
	"GET /admin/platform/gen/list":          {codes: []string{"dev:gen:list"}},
	"GET /admin/platform/gen/detail":        {codes: []string{"dev:gen:detail"}},
	"GET /admin/platform/gen/preview":       {codes: []string{"dev:gen:preview"}},
	"GET /admin/platform/gen/selects":       {codes: []string{"dev:gen:list"}},
	"POST /admin/platform/gen/edit":         {codes: []string{"dev:gen:edit"}},
	"POST /admin/platform/gen/delete":       {codes: []string{"dev:gen:delete"}},
	"POST /admin/platform/gen/sync-columns": {codes: []string{"dev:gen:sync"}},
	"POST /admin/platform/gen/execute":      {codes: []string{"dev:gen:execute"}},
	"POST /admin/platform/gen/create-table": {codes: []string{"dev:gen:edit"}},

	"GET /admin/platform/package/list":         {codes: []string{"tenant:package:list"}},
	"GET /admin/platform/package/detail":       {codes: []string{"tenant:package:detail"}},
	"GET /admin/platform/package/sync-preview": {codes: []string{"tenant:package:sync-preview"}},
	"POST /admin/platform/package/edit":        {codes: []string{"tenant:package:edit"}},
	"POST /admin/platform/package/delete":      {codes: []string{"tenant:package:delete"}},
	"POST /admin/platform/package/status":      {codes: []string{"tenant:package:edit"}},
	"POST /admin/platform/package/sync":        {codes: []string{"tenant:package:sync"}},

	"GET /admin/platform/tenant/list":                  {codes: []string{"tenant:list"}},
	"GET /admin/platform/tenant/detail":                {codes: []string{"tenant:detail"}},
	"GET /admin/platform/tenant/stats":                 {codes: []string{"tenant:stats"}},
	"GET /admin/platform/tenant/renew-records":         {codes: []string{"tenant:renew-record:list"}},
	"POST /admin/platform/tenant/edit":                 {codes: []string{"tenant:edit"}},
	"POST /admin/platform/tenant/delete":               {codes: []string{"tenant:delete"}},
	"POST /admin/platform/tenant/batch-status":         {codes: []string{"tenant:batch-status"}},
	"POST /admin/platform/tenant/status":               {codes: []string{"tenant:status"}},
	"POST /admin/platform/tenant/maintenance":          {codes: []string{"tenant:status"}},
	"POST /admin/platform/tenant/platform-maintenance": {codes: []string{"tenant:status"}},
	"POST /admin/platform/tenant/archive":              {codes: []string{"tenant:delete"}},
	"POST /admin/platform/tenant/quota":                {codes: []string{"tenant:quota"}},
	"POST /admin/platform/tenant/renew":                {codes: []string{"tenant:renew"}},
	"GET /admin/platform/tenant/admins":                {codes: []string{"tenant:admin-password:reset"}},
	"POST /admin/platform/tenant/admin-password/reset": {codes: []string{"tenant:admin-password:reset"}},
	// 创建中和创建失败的租户：查看沿用租户列表的权限，重试、取消沿用新增租户的权限。
	"GET /admin/platform/tenant/provision/list":    {codes: []string{"tenant:list"}},
	"POST /admin/platform/tenant/provision/retry":  {codes: []string{"tenant:edit"}},
	"POST /admin/platform/tenant/provision/cancel": {codes: []string{"tenant:edit"}},
	// 数据已清除的租户：查看沿用租户列表的权限，重新开通走新增租户（tenant:edit）。
	"GET /admin/platform/tenant/purged/list": {codes: []string{"tenant:list"}},

	"GET /admin/platform/commerce/order/list":             {codes: []string{"tenant:commerce:list"}},
	"POST /admin/platform/commerce/order/create":          {codes: []string{"tenant:commerce:order"}},
	"POST /admin/platform/commerce/order/pay":             {codes: []string{"tenant:commerce:pay"}},
	"POST /admin/platform/commerce/order/close":           {codes: []string{"tenant:commerce:order"}},
	"POST /admin/platform/commerce/contract/batch-review": {codes: []string{"tenant:commerce:contract"}},
	"POST /admin/platform/commerce/order/batch-close":     {codes: []string{"tenant:commerce:batch-close"}},
	"GET /admin/platform/commerce/payment/list":           {codes: []string{"tenant:commerce:list"}},
	"GET /admin/platform/commerce/payment/channel-list":   {codes: []string{"tenant:commerce:pay"}},
	"GET /admin/platform/commerce/payment/config":         {codes: []string{"tenant:commerce:config"}},
	"POST /admin/platform/commerce/payment/config/save":   {codes: []string{"tenant:commerce:config"}},
	"GET /admin/platform/commerce/refund/list":            {codes: []string{"tenant:commerce:pay"}},
	"POST /admin/platform/commerce/refund/create":         {codes: []string{"tenant:commerce:pay"}},
	"GET /admin/platform/commerce/invoice/list":           {codes: []string{"tenant:commerce:invoice"}},
	"POST /admin/platform/commerce/invoice/apply":         {codes: []string{"tenant:commerce:invoice"}},
	"POST /admin/platform/commerce/invoice/status":        {codes: []string{"tenant:commerce:invoice"}},
	"GET /admin/platform/commerce/contract/list":          {codes: []string{"tenant:commerce:contract"}},
	"POST /admin/platform/commerce/contract/save":         {codes: []string{"tenant:commerce:contract"}},
	"POST /admin/platform/commerce/contract/status":       {codes: []string{"tenant:commerce:contract"}},

	"GET /admin/platform/backup/list":         {codes: []string{"tenant:backup:list"}},
	"POST /admin/platform/backup/export":      {codes: []string{"tenant:backup:export"}},
	"POST /admin/platform/backup/restore":     {codes: []string{"tenant:backup:restore"}},
	"GET /admin/platform/backup/restore/list": {codes: []string{"tenant:backup:restore"}},
	"GET /admin/platform/backup/download":     {codes: []string{"tenant:backup:download"}},
	// 从备份恢复会员资料沿用备份恢复的权限码（2026-12-15 维护人定，不新增）：发起、查看进度和明细都要它。
	"POST /admin/platform/backup/member-restore/create": {codes: []string{"tenant:backup:restore"}},
	"GET /admin/platform/backup/member-restore/list":    {codes: []string{"tenant:backup:restore"}},
	"GET /admin/platform/backup/member-restore/detail":  {codes: []string{"tenant:backup:restore"}},
}

var permissionRulesMu sync.RWMutex

func registerPermissionRule(method, path string, rule permissionRule) {
	permissionRulesMu.Lock()
	defer permissionRulesMu.Unlock()
	permissionRules[strings.ToUpper(method)+" "+normalizePermissionPath(path)] = rule
}

// RegisterPermissionRule allows generated controllers to register their route permissions.
func RegisterPermissionRule(method, path string, codes []string, createCode, updateCode string) {
	registerPermissionRule(method, path, permissionRule{
		codes:      append([]string(nil), codes...),
		createCode: createCode,
		updateCode: updateCode,
	})
}

// deletedDataRouteActions 是回收站各接口要认的权限动作：查看和预览认 :deleted:list，恢复、永久删除各认自己的动作；
// 服务层还会按所选资源再查一遍（查看加动作同时具备）。
var deletedDataRouteActions = map[string]string{
	"GET /admin/deleted-data/list":     "list",
	"POST /admin/deleted-data/preview": "list",
	"POST /admin/deleted-data/restore": "restore",
	"POST /admin/deleted-data/purge":   "purge",
}

// RegisterDeletedDataResource 由生成的控制器在 init 里调用：回收站接口的权限规则加上生成模块的
// <资源>:deleted:list|restore|purge。资源必须已登记在回收站目录（recyclecatalog.RegisterGeneratedResource），否则启动即失败。
func RegisterDeletedDataResource(resource string) {
	if !recyclecatalog.IsDeletedDataPermission(resource + ":deleted:list") {
		panic("recycle bin resource " + resource + " is not registered")
	}
	permissionRulesMu.Lock()
	defer permissionRulesMu.Unlock()
	for key, action := range deletedDataRouteActions {
		rule := permissionRules[key]
		permissionRules[key] = permissionRule{codes: append(append([]string(nil), rule.codes...), resource+":deleted:"+action)}
	}
}

// Permission 按菜单按钮权限码拦截后台写操作。
func Permission(r *ghttp.Request) {
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	if !canAccessPlatformControlPath(tenantId, r.URL.Path) {
		r.SetError(inputerror.New(consts.CodeNoPermission, "access.platform_admin_required"))
		return
	}

	if isPermissionExemptRoute(r.Method, r.URL.Path) {
		r.Middleware.Next()
		return
	}

	codes, ok := permissionCodesForRoute(r.Method, r.URL.Path, isUpdatePermissionRequest(r))
	if !ok {
		r.SetError(inputerror.New(consts.CodeNoPermission, "access.route_permission_missing"))
		return
	}

	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	allowed, err := systemaccess.HasAnyAccessCode(r.GetCtx(), userId, codes)
	if err != nil {
		r.SetError(inputerror.New(consts.CodeDbError, "access.permission_check_failed"))
		return
	}
	if !allowed {
		r.SetError(inputerror.New(consts.CodeNoPermission, "access.forbidden"))
		return
	}

	r.Middleware.Next()
}

func isPermissionExemptRoute(method, path string) bool {
	key := strings.ToUpper(method) + " " + normalizePermissionPath(path)
	switch key {
	case "POST /admin/auth/logout",
		"POST /admin/auth/unlock",
		"GET /admin/auth/codes",
		"GET /admin/auth/field-access",
		"GET /admin/user/info",
		"GET /admin/user/profile",
		"POST /admin/user/profile",
		"POST /admin/user/verify-contact",
		"POST /admin/user/profile/avatar",
		"POST /admin/user/avatar/upload",
		"GET /admin/user/notification-preferences",
		"POST /admin/user/notification-preferences",
		"GET /admin/user/preferences",
		"POST /admin/table-export/file",
		"POST /admin/user/preferences",
		"GET /admin/lock-screen/background",
		"GET /admin/lock-screen/images",
		"GET /admin/lock-screen/preferences",
		"POST /admin/lock-screen/preferences",
		"POST /admin/user/change-password",
		"GET /admin/user/mfa",
		"POST /admin/user/mfa/setup",
		"POST /admin/user/mfa/enable",
		"POST /admin/user/mfa/disable",
		"POST /admin/user/mfa/recovery-codes",
		"GET /admin/notice/inbox",
		"GET /admin/notice/inbox/detail",
		"POST /admin/notice/inbox/read-batch",
		"POST /admin/notice/inbox/read",
		"POST /admin/notice/inbox/read-all",
		"POST /admin/notice/inbox/dismiss",
		"POST /admin/notice/inbox/clear",
		"GET /admin/notice/inbox/stream",
		"GET /admin/job-center/executions/logs/stream",
		"GET /admin/menu/all",
		"GET /admin/dict-data/options":
		return true
	default:
		return false
	}
}

// AccountGuard 校验账号当前可用状态，并在需要时限制需要修改密码或绑定二次验证的账号访问业务接口。
func AccountGuard(r *ghttp.Request) {
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	if tenantId == "" || userId == 0 {
		r.Middleware.Next()
		return
	}

	var row struct {
		Id                      int64       `json:"id"`
		Status                  int         `json:"status"`
		ValidFrom               *gtime.Time `json:"valid_from"`
		ValidUntil              *gtime.Time `json:"valid_until"`
		PasswordChangeRequestID int64       `json:"password_change_request_id"`
		MustChangePassword      bool        `json:"must_change_password"`
		IdentitySourceId        int64       `json:"identity_source_id"`
		LocalLoginEnabled       bool        `json:"local_login_enabled"`
		MfaRequired             bool        `json:"mfa_required"`
		MfaEnabledAt            *gtime.Time `json:"mfa_enabled_at"`
		PasswordChangedAt       *gtime.Time `json:"password_changed_at"`
		SessionVersion          int64       `json:"session_version"`
	}
	mfaSetupRequired := false
	passwordExpired := false
	ipAllowed := true
	if err := tenancy.Service().WithTenantContext(r.GetCtx(), tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := dao.AdminUser.Ctx(ctx).TX(tx).
			Fields("id, status, identity_source_id, local_login_enabled, valid_from, valid_until, must_change_password, password_change_request_id, mfa_required, mfa_enabled_at, password_changed_at, COALESCE((SELECT version FROM auth_session_version WHERE tenant_id = admin_user.tenant_id AND principal_type = 'admin' AND principal_id = admin_user.id), 0) AS session_version").
			Where(do.AdminUser{Id: userId, TenantId: tenantId}).
			Scan(&row); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		ipAllowed = systemauth.AdminIPAllowedTx(ctx, tx, tenantId, bizctx.ClientIP(ctx))
		if row.Id != 0 && !isMfaSetupExemptRoute(r.Method, r.URL.Path) {
			mfaSetupRequired = systemcredential.AccountMfaSetupRequiredTx(ctx, tx, tenantId, row.MfaEnabledAt, row.MfaRequired)
		}
		if row.Id != 0 && !row.MustChangePassword && !isForcePasswordChangeExemptRoute(r.Method, r.URL.Path) {
			passwordExpired = systemcredential.AdminPasswordExpiredTx(ctx, tx, tenantId, row.PasswordChangedAt, row.LocalLoginEnabled, row.IdentitySourceId)
		}
		return systemsession.ValidateAdminIdentityTx(ctx, tx, tenantId, userId, row.IdentitySourceId)
	}); err != nil {
		r.SetError(inputerror.New(consts.CodeNotLoggedIn, "access.account_inactive"))
		return
	}
	if row.Id == 0 {
		r.SetError(inputerror.New(consts.CodeNotLoggedIn, "auth.session_expired"))
		return
	}
	// 后台登录 IP 白名单对每个请求都生效：令牌被带到名单外的网络也不能用，回到登录页后在允许的网络下重新登录。
	if !ipAllowed {
		r.SetError(inputerror.New(consts.CodeNotLoggedIn, systemauth.AdminIPNotAllowedKey))
		return
	}
	if !systemsession.SessionVersionsMatch(row.SessionVersion, r.GetCtxVar(consts.CtxKeySessionVersion).Int64()) {
		// 只清理这个过期会话自己的标记；版本更新后重新登录的会话仍然有效。
		if cleanupErr := systemsession.Online().RemoveStaleSession(r.GetCtx(), tenantId, userId, r.GetCtxVar(consts.CtxKeySessionId).String()); cleanupErr != nil {
			g.Log().Warningf(r.GetCtx(), "清理过期账号会话失败 error=%s", safelog.DiagnosticError(cleanupErr))
		}
		r.SetError(inputerror.New(consts.CodeNotLoggedIn, "auth.session_expired"))
		return
	}
	accountStatus := systemaccess.AccountEffectiveStatusAt(time.Now(), row.Status, row.ValidFrom, row.ValidUntil)
	if accountStatus != systemaccess.AccountEffectiveStatusActive {
		if removeErr := systemsession.Online().CleanupSession(r.GetCtx(), tenantId, userId); removeErr != nil {
			g.Log().Warningf(r.GetCtx(), "清理失效账号会话失败 error=%s", safelog.DiagnosticError(removeErr))
		}
		r.SetError(inputerror.New(consts.CodeNotLoggedIn, systemaccess.AccountEffectiveStatusKey(accountStatus)))
		return
	}
	if isForcePasswordChangeExemptRoute(r.Method, r.URL.Path) {
		r.Middleware.Next()
		return
	}
	if bizctx.Current(r.GetCtx()).RequiresPasswordChange(row.PasswordChangeRequestID) {
		r.SetError(inputerror.New(consts.CodeNoPermission, "access.password_change_requested"))
		return
	}
	if row.MustChangePassword {
		r.SetError(inputerror.New(consts.CodeNoPermission, "access.initial_password_change_required"))
		return
	}
	// 本地密码超过有效天数：与首次改密相同，只能使用修改密码需要的接口。
	if passwordExpired {
		r.SetError(inputerror.New(consts.CodeNoPermission, "access.password_expired"))
		return
	}
	// 租户要求后台账号开启二次验证而账号尚未绑定：令牌照常签发，但只能使用绑定二次验证需要的接口。
	if mfaSetupRequired {
		r.SetError(mfaSetupRequiredError())
		return
	}
	r.Middleware.Next()
}

// mfaSetupRequiredError 是尚未绑定二次验证的账号访问其他接口时的错误；专用错误码让前端转到绑定页，
// 包括会话中途才被要求绑定的情况（例如刚在系统配置里打开「要求后台账号开启二次验证」）。
func mfaSetupRequiredError() error {
	return inputerror.New(consts.CodeMfaSetupRequired, "access.mfa_setup_required")
}

// isMfaSetupExemptRoute 是尚未绑定二次验证时仍可使用的接口：修改密码阶段可用的接口，加上查看、开始绑定和确认二次验证。
func isMfaSetupExemptRoute(method, path string) bool {
	if isForcePasswordChangeExemptRoute(method, path) {
		return true
	}
	switch strings.ToUpper(method) + " " + normalizePermissionPath(path) {
	case "GET /admin/user/mfa", "POST /admin/user/mfa/setup", "POST /admin/user/mfa/enable":
		return true
	default:
		return false
	}
}

func isForcePasswordChangeExemptRoute(method, path string) bool {
	key := strings.ToUpper(method) + " " + normalizePermissionPath(path)
	switch key {
	case "POST /admin/auth/logout",
		"POST /admin/auth/unlock",
		"GET /admin/auth/codes",
		"GET /admin/auth/field-access",
		"GET /admin/user/info",
		"GET /admin/user/profile",
		"GET /admin/user/preferences",
		"POST /admin/user/change-password",
		"GET /admin/menu/all":
		return true
	default:
		return false
	}
}

func requiresPermissionRule(method, path string) bool {
	return !isPermissionExemptRoute(method, path)
}

func permissionCodesForRoute(method, path string, isUpdate bool) ([]string, bool) {
	key := strings.ToUpper(method) + " " + normalizePermissionPath(path)
	permissionRulesMu.RLock()
	rule, ok := permissionRules[key]
	permissionRulesMu.RUnlock()
	if !ok {
		return nil, false
	}

	if rule.createCode != "" || rule.updateCode != "" {
		if isUpdate {
			return []string{rule.updateCode}, true
		}
		return []string{rule.createCode}, true
	}

	return rule.codes, len(rule.codes) > 0
}

func normalizePermissionPath(path string) string {
	if path == "" {
		return "/"
	}
	if path != "/" {
		path = strings.TrimRight(path, "/")
	}
	if path == "/api/v1" {
		return "/"
	}
	if strings.HasPrefix(path, "/api/v1/") {
		path = strings.TrimPrefix(path, "/api/v1")
	}
	return path
}

func isUpdatePermissionRequest(r *ghttp.Request) bool {
	if r.Method != http.MethodPost {
		return false
	}
	return requestCarriesRecordID(r.GetRequestMap())
}

var recordIDCanonicalKey = fieldpolicy.CanonicalParamKey("id")

// requestCarriesRecordID 判断请求是否指向已有记录。GoFrame 绑定参数时按 Unicode 折叠比较大小写并忽略
// ASCII 符号，这里用同一个规范键名函数识别 id，避免把参数写成 Id、i_d 时按「新增」放行后却修改了已有数据。
// 值直接用绑定 int64 字段时的同一个转换（gconv.Int64 作用于原始值，不先转字符串）：JSON true
// 绑定后是 1、1.5 绑定后是 1，必须按编辑要求权限；"00"、负数、非数字和数组绑定后不大于 0，
// 服务会新建，权限也按新增要求。同时出现多种写法时任一大于 0 即按编辑处理。
func requestCarriesRecordID(params map[string]any) bool {
	for key, value := range params {
		if fieldpolicy.CanonicalParamKey(key) != recordIDCanonicalKey {
			continue
		}
		if gconv.Int64(value) > 0 {
			return true
		}
	}
	return false
}

func isPlatformControlPath(path string) bool {
	path = normalizePermissionPath(path)
	return path == "/admin/platform" ||
		strings.HasPrefix(path, "/admin/platform/")
}

func canAccessPlatformControlPath(tenantId, path string) bool {
	return !isPlatformControlPath(path) || tenantId == "default"
}
