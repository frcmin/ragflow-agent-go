// Copyright 2025 The InfiniFlow Authors. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package agent

// Agent settings constants
const (
	// FloatZero is used for floating point comparisons
	FloatZero = 1e-8

	// ParamMaxDepth is the maximum depth for parameter parsing
	ParamMaxDepth = 5

	// MaxConcurrentChats is the maximum number of concurrent chat requests
	MaxConcurrentChats = 10

	// ComponentExecTimeout is the default component execution timeout in seconds
	ComponentExecTimeout = 600

	// DeprecatedParams tracking constants
	FeedDeprecatedParams = "_feeded_deprecated_params"
	DeprecatedParams     = "_deprecated_params"
	UserFeedParams       = "_user_feeded_params"
	IsRawConf            = "_is_raw_conf"
)

// Variable reference pattern for matching {component_id@variable_name} or {sys.xxx}
const VariableRefPattern = `\{* *\{([a-zA-Z:0-9]+@[A-Za-z0-9_.]+|sys\.[A-Za-z0-9_.]+|env\.[A-Za-z0-9_.]+)\} *\}*`
