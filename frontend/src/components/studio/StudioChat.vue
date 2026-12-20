<template>
  <section class="studio-workspace" :style="mobile ? viewport : undefined">
    <template v-if="mobile">
      <header class="mobile-bar">
        <button type="button" :aria-label="t('studio.history')" @click="panel = 'drawer'"><Icon name="chatHistory" size="lg" /></button>
        <button type="button" class="mobile-model" :aria-label="`${t('studio.settings')} · ${model} · ${groupName}`" @click="panel = 'sheet'">
          <span><span class="truncate">{{ model || t('studio.chooseChatModel') }}</span><Icon name="chevronDown" size="sm" /></span>
          <small class="truncate">{{ groupName }}</small>
        </button>
        <button type="button" class="mobile-new" :aria-label="t('studio.newChat')" :disabled="newDisabled" :aria-disabled="newDisabled" @click="startChat">
          <Icon name="edit" size="lg" />
        </button>
      </header>

      <div ref="transcript" class="mobile-transcript" @scroll="trackScroll">
        <div v-if="!visible.length" class="mobile-welcome">
          <h2>{{ t(mode === 'image' ? 'studio.imageWelcome' : 'studio.videoWelcome') }}</h2>
          <p>{{ t('studio.mobilePreviewHint') }}</p>
          <div>
            <button v-for="idea in ideas" :key="idea" type="button" :disabled="busy" @click="prompt = t(`studio.${idea}Prompt`)">
              {{ t(`studio.${idea}`) }}
            </button>
          </div>
        </div>
        <div v-else class="mobile-results">
          <article v-for="turn in listTurns" :key="turn.id" class="mobile-turn">
            <div class="mobile-user">
              <div v-if="turn.references?.length" class="flex flex-wrap gap-1.5">
                <img v-for="(src, i) in turn.references" :key="i" :src="src" :alt="`${t('studio.referenceImage')} ${i + 1}`" referrerpolicy="no-referrer" />
              </div>
              <p>{{ turn.prompt }}</p>
            </div>
            <div class="mobile-reply">
              <div v-if="turn.status === 'sending' || turn.status === 'pending'" class="mobile-pending" :class="{ widescreen: mode === 'video' }">
                {{ t('studio.generatingNow') }}…
              </div>
              <div v-else-if="turn.images?.length || turn.image" class="mobile-images" :class="{ multiple: (turn.images?.length || 0) > 1 }">
                <img v-for="(src, i) in resultImages(turn)" :key="i" :src="src" :alt="t('studio.imageResult')" referrerpolicy="no-referrer" @load="followMedia" />
              </div>
              <div v-else-if="mode === 'video' && turn.task && turn.status === 'ready'" class="mobile-video widescreen">
                <video v-if="videos[turn.id]" controls preload="metadata" :src="videos[turn.id].url" @loadedmetadata="readVideoSpec(turn.id, $event)" />
                <button v-else type="button" :aria-label="t('studio.preview')" :disabled="checking.has(turn.id)" @click="preview(turn)"><Icon name="play" size="lg" /></button>
                <span v-if="videoSpecs[turn.id]">{{ videoSpecs[turn.id] }}</span>
              </div>
              <div v-if="turn.status !== 'failed'" class="mobile-meta">
                <span>{{ turn.model }} · {{ t(`studio.${turn.submissionState || turn.status}`) }}</span>
                <button v-if="turn.status === 'pending'" type="button" :disabled="checking.has(turn.id)" @click="poll(turn)">{{ t('studio.poll') }}</button>
                <a v-if="videos[turn.id]" :href="videos[turn.id].url" target="_blank" rel="noopener noreferrer"
                  :download="videos[turn.id].extension ? `video-${turn.id}.${videos[turn.id].extension}` : undefined">
                  {{ t(videos[turn.id].extension ? 'studio.download' : 'studio.originalVideo') }}
                </a>
                <a v-for="(src, i) in resultImages(turn)" :key="i" :href="src" :download="safeRemote(src) ? undefined : `image-${i + 1}`" target="_blank" rel="noopener noreferrer">
                  {{ t(safeRemote(src) ? 'studio.openOriginalImage' : 'studio.download') }}{{ (turn.images?.length || 0) > 1 ? ` ${i + 1}` : '' }}
                </a>
              </div>
              <div v-if="turn.error || turn.imageSaveFailed || turn.status === 'failed'" class="mobile-failure">
                <p>{{ turn.imageSaveFailed ? t(turn.refunded ? 'studio.imageRefundSuccess' : 'studio.imageRefundPending') : turn.error || t('studio.failed') }}</p>
                <button v-if="turn.status === 'failed'" type="button" :disabled="busy || removingFailed || checking.has(turn.id)" @click="requestFailedRemoval([turn])">{{ t('studio.removeRecord') }}</button>
              </div>
              <p v-if="turn.refunded" class="text-xs text-emerald-700 dark:text-emerald-300">{{ t('studio.refunded') }}</p>
              <p v-if="turn.released" class="mobile-error">{{ t('studio.released') }}</p>
              <p v-if="turn.task?.startsWith('studio-')" class="mobile-detail">{{ t('studio.submissionID') }} {{ turn.task }}</p>
              <button v-if="turn.references?.length" type="button" class="mobile-reuse" :disabled="busy || attaching" @click="references = [...turn.references]">{{ t('studio.reuseReferences') }}</button>
            </div>
          </article>
          <BatchGrid v-for="(rows, index) in batches" :key="rows[0].batch" :rows="rows" :number="index + 1" />
        </div>
      </div>

      <form class="mobile-form" @submit.prevent="batch ? requestBatch() : send()" @dragover.prevent @drop.prevent="attachFiles($event.dataTransfer?.files)" @paste="pasteFiles">
        <div class="mobile-capsule">
          <div v-if="showReferences && references.length" class="chat-thumbs flex">
            <div v-for="(src, i) in references" :key="i" class="relative">
              <img :src="src" :alt="`${t('studio.referenceImage')} ${i + 1}`" class="object-cover" referrerpolicy="no-referrer" />
              <button type="button" class="absolute grid place-items-center text-white" :aria-label="t('studio.clearRef')" :disabled="busy || attaching" @click="references.splice(i, 1)"><Icon name="x" /></button>
            </div>
          </div>
          <div class="mobile-row">
            <button v-if="supportsReferences" type="button" :aria-label="t(mode === 'image' ? 'studio.addImages' : 'studio.addFirstFrame')"
              :disabled="busy || attaching || (showReferences && references.length >= referenceLimit)" @click="picker?.click()"><Icon name="plus" size="lg" /></button>
            <input ref="picker" type="file" hidden :multiple="mode === 'image'" :accept="referenceFileTypes" @change="selectFiles" />
            <textarea ref="input" v-model="prompt" required maxlength="12000" rows="1" class="chat-input" :class="{ 'without-attachment': !supportsReferences }"
              :aria-label="t(batch ? 'studio.batchPrompt' : 'studio.prompt')" :placeholder="t(batch ? 'studio.batchPlaceholder' : mode === 'image' ? 'studio.emptyImage' : 'studio.emptyVideo')"
              :disabled="busy || loading" @keydown="batch || promptKeydown($event)" />
            <button type="submit" class="mobile-send" :disabled="batch ? !canSendBatch : !canSend" :aria-label="batch ? t('studio.batchSubmit', { count: batchLines.length, images: batchLines.length * batchImagesPerLine }) : t('studio.sendText')">
              <span><Icon name="arrowUp" /></span>
            </button>
          </div>
        </div>
        <div v-if="seedreamImage && /[@＠]$/.test(prompt) && references.length" class="mobile-mentions">
          <button v-for="(src, i) in references" :key="i" type="button" @click="mentionReference(i); input?.focus()">
            <img :src="src" alt="" class="h-6 w-6 rounded object-cover" />{{ t('studio.referenceImage') }}{{ i + 1 }}
          </button>
        </div>
        <p v-if="busy" role="status">{{ batchProgress ? t('studio.batchSubmitting', batchProgress) : t('studio.sending') }}</p>
        <p v-if="batch" :class="{ 'mobile-error': batchLines.length > batchLimit }">
          {{ t('studio.batchLines', { count: batchLines.length, limit: batchLimit }) }}
          <span v-if="batchLines.length > batchLimit" role="alert">{{ t('studio.batchTooMany', { limit: batchLimit }) }}</span>
        </p>
        <p v-if="error || invalidSeedreamReference" role="alert" class="mobile-error">{{ error || t('studio.seedreamReferenceFormat') }}</p>
        <p v-if="modelWarning" role="status">{{ t('studio.modelListError') }}</p>
        <button type="button" class="mobile-spec" @click="panel = 'sheet'">
          <template v-if="mode === 'video'">{{ videoMode === 'videoReference' ? t('studio.videoReference') : `${t('studio.seconds', { value: duration })} · ${resolution} · ${ratio}` }}</template>
          <template v-else-if="geminiImage">{{ geminiSize || t('studio.automatic') }} · {{ geminiRatio || t('studio.automatic') }}</template>
          <template v-else-if="seedreamImage">{{ seedreamRatio }} · {{ seedreamResolution }} · ×{{ seedreamCount }}</template>
          <template v-else>{{ imageRatios[imageSize] || t('studio.automatic') }} · ×{{ imageCount }}</template>
          <Icon name="chevronDown" size="sm" />
        </button>
      </form>

      <DefineSettings>
        <div class="sheet-links"><RouterLink to="/keys">{{ t('studio.manageKeys') }}</RouterLink></div>
        <h3 class="sheet-title">{{ t('studio.model') }}</h3>
        <div class="sheet-options">
          <input v-if="manualModel" v-model="model" :placeholder="t('studio.modelHint')" :aria-label="t('studio.model')" :disabled="busy" />
          <p v-else-if="!models.length">{{ t(fetchingModels ? 'studio.loading' : 'studio.noChatModel') }}</p>
          <template v-else>
            <button v-for="id in models" :key="id" type="button" :aria-pressed="model === id" :disabled="busy || fetchingModels" @click="model = id">
              {{ id }}<Icon v-if="model === id" name="check" size="sm" />
            </button>
          </template>
        </div>
        <p v-if="modelWarning" role="status" class="mobile-detail">{{ t('studio.modelListError') }}</p>
        <div v-if="key || imageCatalog" class="sheet-links">
          <button type="button" :disabled="busy || fetchingModels" @click="modelRefresh++">{{ t(modelWarning ? 'studio.tryAgain' : 'studio.refreshModels') }}</button>
          <button v-if="models.length" type="button" :disabled="busy" @click="toggleModel">{{ t(manualModel ? 'studio.modelList' : 'studio.manualModel') }}</button>
        </div>
        <template v-if="mode === 'video' && videoControls">
          <h3 class="sheet-title">{{ t('studio.generationMode') }}</h3>
          <div class="sheet-modes">
            <button v-for="kind in videoModes" :key="kind" type="button" :aria-pressed="videoMode === kind" :disabled="busy" @click="videoMode = kind">{{ t(`studio.${kind}`) }}</button>
          </div>
          <div v-if="videoMode === 'videoReference'" class="sheet-options mt-2">
            <label>{{ t('studio.referenceVideoURL') }}<input v-model.trim="videoURL" type="url" placeholder="https://…" required :disabled="busy" /></label>
            <label v-if="discount">{{ t('studio.referenceSeconds') }}<input v-model.number="referenceSeconds" type="number" min="0.01" max="3600" step="any" required :disabled="busy" /></label>
          </div>
        </template>
        <h3 class="sheet-title">{{ t('studio.params') }}</h3>
        <div class="sheet-options sheet-params">
          <template v-if="mode === 'video'">
            <template v-if="videoControls">
              <label>{{ t('studio.resolution') }}<select v-model="resolution" :disabled="busy"><option v-for="value in resolutions" :key="value">{{ value }}</option></select></label>
              <label>{{ t('studio.duration') }}<select v-model.number="duration" :disabled="busy"><option v-for="value in durations" :key="value" :value="value">{{ t('studio.seconds', { value }) }}</option></select></label>
              <label>{{ t('studio.aspectRatio') }}<select v-model="ratio" :disabled="busy"><option v-for="value in ratios" :key="value">{{ value }}</option></select></label>
            </template>
            <p v-else>{{ t('studio.paramsPreset') }}</p>
          </template>
          <template v-else-if="geminiImage">
            <label>{{ t('studio.resolution') }}
              <select v-model="geminiSize" :disabled="busy">
                <option value="">{{ t('studio.automatic') }}</option>
                <option v-for="size in ['1K', '2K', '4K']" :key="size">{{ size }}</option>
              </select>
            </label>
            <label>{{ t('studio.aspectRatio') }}
              <select v-model="geminiRatio" :disabled="busy">
                <option value="">{{ t('studio.automatic') }}</option>
                <option v-for="value in ['1:1', '16:9', '9:16', '4:3', '3:4']" :key="value">{{ value }}</option>
              </select>
            </label>
          </template>
          <template v-else-if="seedreamImage">
            <label>{{ t('studio.aspectRatio') }}
              <select v-model="seedreamRatio" :disabled="busy"><option v-for="value in ['1:1', '16:9', '9:16', '4:3', '3:4', '3:2', '2:3', '21:9']" :key="value">{{ value }}</option></select>
            </label>
            <label>{{ t('studio.resolution') }}<select v-model="seedreamResolution" :disabled="busy"><option>1K</option><option>2K</option></select></label>
            <label>{{ t('studio.imageCount') }}<select v-model.number="seedreamCount" :disabled="busy"><option v-for="n in 4" :key="n" :value="n">{{ n }}</option></select></label>
          </template>
          <template v-else-if="imageControls || !model.trim()">
            <label>{{ t('studio.imageSize') }}
              <select v-model="imageSize" :disabled="busy">
                <option value="">{{ t('studio.automatic') }}</option>
                <option v-for="(name, size) in imageRatios" :key="size" :value="size">{{ name }}</option>
              </select>
            </label>
            <label v-if="gptImage || !model.trim()">{{ t('studio.quality') }}
              <select v-model="imageQuality" :disabled="busy">
                <option value="">{{ t('studio.automatic') }}</option>
                <option v-for="level in ['low', 'medium', 'high']" :key="level" :value="level">{{ t(`studio.${level}`) }}</option>
              </select>
            </label>
            <label>{{ t('studio.imageCount') }}<select v-model.number="imageCount" :disabled="busy"><option v-for="n in 3" :key="n" :value="n">{{ n }}</option></select></label>
            <p v-if="!model.trim()">{{ t('studio.paramsPreset') }}</p>
          </template>
          <p v-else>{{ t('studio.paramsDefault') }}</p>
          <label v-if="mode === 'image' ? !batch && reusableImage && !references.length : visible.length">
            {{ t(mode === 'image' ? 'studio.usePrevious' : 'studio.continueVideo') }}
            <input v-model="withContext" type="checkbox" role="switch" :disabled="busy" />
          </label>
        </div>
        <div class="sheet-foot">
          <strong>{{ t('studio.billingTitle') }}</strong>
          <p>{{ t(mode === 'video' ? 'studio.billing' : 'studio.groupBilling') }}{{ mode === 'video' && discount ? ' ' + t('studio.estimatedVideo') : '' }}</p>
          <p>{{ t('studio.billingLocal') }}</p>
        </div>
      </DefineSettings>

      <!-- The picker must stay mounted while the sheet is closed: send acquires its key lazily. -->
      <StudioGroupPicker v-if="mode === 'image'" ref="groupPicker" class="mobile-picker" :owner="owner" mode="image" :disabled="busy || loading"
        @catalog="imageCatalog = $event" @select="selectImageKey" #default="picker">
        <ChatMobilePanel :open="panel === 'sheet'" kind="sheet" :label="t('studio.settings')" @close="panel = null">
          <h3 class="sheet-title">{{ t('studio.imageGroupLabel') }}</h3>
          <div class="sheet-options" data-chat-groups>
            <p v-if="!picker.groups.length">{{ picker.placeholder }}</p>
            <button v-for="option in picker.groups" :key="option.id" type="button" :aria-pressed="picker.selected === option.id"
              :disabled="busy || loading || picker.resolving" @click="picker.choose(option.id)">
              {{ option.name }}<Icon v-if="picker.selected === option.id" name="check" size="sm" />
            </button>
          </div>
          <p v-if="picker.resolving" role="status">{{ t('studio.preparingKey') }}</p>
          <p v-if="picker.failure" class="mobile-error" role="alert">{{ picker.failure }} <button type="button" class="underline" :disabled="busy" @click="picker.retry">{{ t('studio.tryAgain') }}</button></p>
          <MobileSettings />
        </ChatMobilePanel>
      </StudioGroupPicker>
      <ChatMobilePanel v-else :open="panel === 'sheet'" kind="sheet" :label="t('studio.settings')" @close="panel = null">
        <h3 class="sheet-title">{{ t('studio.videoKey') }}</h3>
        <div class="sheet-options" data-chat-groups>
          <button v-for="k in keys" :key="k.id" type="button" :aria-pressed="keyId === k.id" :disabled="busy || loading" @click="keyId = k.id">
            {{ k.group?.name && k.group.name !== k.name ? `${k.group.name} · ${k.name}` : k.name }}<Icon v-if="keyId === k.id" name="check" size="sm" />
          </button>
          <p v-if="!keys.length">{{ t(loading ? 'studio.loading' : 'studio.noKey') }}</p>
        </div>
        <MobileSettings />
      </ChatMobilePanel>

      <ChatMobilePanel :open="panel === 'drawer'" kind="drawer" :label="t('studio.history')" @close="panel = null">
        <div class="mobile-history">
          <ChatMobileHistory :items="historyItems" :active="thread" :busy="busy || removingFailed" :new-disabled="newDisabled" @new="startChat"
            @select="id => { thread = id; panel = null }" @remove="id => { deletingThread = id; panel = null }" />
          <nav class="mobile-more" :aria-label="t('studio.more')">
            <RouterLink to="/api-docs"><Icon name="document" />{{ t('studio.apiDocs') }}</RouterLink>
            <RouterLink v-if="mode === 'image'" :to="batch ? '/studio/image' : '/studio/image?batch=1'">
              <Icon name="grid" />{{ t(batch ? 'studio.singleMode' : 'studio.batchImage') }}
            </RouterLink>
            <RouterLink v-if="mode === 'image' && allowBatchTasks" to="/batch-image"><Icon name="clock" />{{ t('studio.batchTasks') }}</RouterLink>
            <RouterLink to="/keys"><Icon name="key" />{{ t('studio.manageKeys') }}</RouterLink>
            <button v-if="failedTurns.length" type="button" :disabled="busy || removingFailed || failedTurns.some(turn => checking.has(turn.id))"
              @click="panel = null; requestFailedRemoval(failedTurns)">
              <Icon name="trash" />{{ t('studio.clearFailed') }}<span>{{ failedTurns.length }}</span>
            </button>
          </nav>
        </div>
      </ChatMobilePanel>
      <ConfirmDialog :show="!!deletingThread" :title="t('studio.deleteChat')" :message="t('studio.deleteHint')" :confirm-text="t('common.delete')"
        danger @cancel="deletingThread = undefined" @confirm="deleteThread" />
    </template>
    <template v-else>
    <!-- 左侧：生成设置 -->
    <aside class="studio-panel studio-settings" :aria-label="t('studio.settings')">
      <form
        class="studio-form"
        @submit.prevent="batch ? requestBatch() : send()"
        @dragover.prevent="supportsReferences && !busy"
        @drop.prevent="attachFiles($event.dataTransfer?.files)"
        @paste="pasteFiles"
      >
        <header class="studio-panel-head">
          <h2>{{ t('studio.settings') }}</h2>
          <span v-if="mode === 'image'" class="studio-mode">
            {{ t(batch ? 'studio.batchImage' : 'studio.singleMode') }}
          </span>
          <span v-else class="studio-engine" :title="model || undefined">{{
            seedance ? 'Seedance' : grok ? 'Grok Video' : model || '—'
          }}</span>
        </header>

        <StudioGroupPicker v-if="mode === 'image'" ref="groupPicker" @catalog="imageCatalog = $event" :owner="owner" mode="image" :disabled="busy || loading" @select="selectImageKey" />
        <label v-else class="studio-field">
          <span class="studio-label">{{ t('studio.videoKey') }}</span>
          <select v-model="keyId" class="input" :disabled="busy || loading">
            <option v-for="k in keys" :key="k.id" :value="k.id">
              {{ k.group?.name && k.group.name !== k.name ? `${k.group.name} · ${k.name}` : k.name }}
            </option>
          </select>
        </label>
        <p v-if="mode === 'video' && !loading && !keys.length" class="studio-note">
          {{ t('studio.noKey') }}
          <RouterLink class="studio-link" to="/keys">{{ t('studio.manageKeys') }}</RouterLink>
        </p>

        <!-- 模型 -->
        <label class="studio-field">
          <span class="studio-label">{{ t('studio.model') }}</span>
          <select v-if="!manualModel" v-model="model" class="input" :disabled="busy || fetchingModels">
            <option v-if="!models.length" value="">{{ t(fetchingModels ? 'studio.loading' : 'studio.modelHint') }}</option>
            <option v-for="id in models" :key="id" :value="id">{{ id }}</option>
          </select>
          <input v-else v-model="model" class="input" :disabled="busy" :placeholder="t('studio.modelHint')" />
        </label>
        <p v-if="modelWarning && keys.length" role="status" class="studio-note">{{ t('studio.modelListError') }}</p>
        <div v-if="key" class="studio-inline-links">
          <button v-if="models.length" type="button" class="studio-link" :disabled="busy" @click="toggleModel">
            {{ t(manualModel ? 'studio.modelList' : 'studio.manualModel') }}
          </button>
          <button type="button" class="studio-link" :disabled="busy || fetchingModels" @click="modelRefresh++">
            {{ t('studio.refreshModels') }}
          </button>
        </div>

        <!-- 参数 -->
        <fieldset class="studio-params">
          <legend class="studio-label">{{ t('studio.params') }}</legend>

          <template v-if="mode === 'video'">
            <template v-if="videoControls || !model.trim()">
              <div class="studio-grid-3">
                <label class="studio-field">
                  <span class="studio-sublabel">{{ t('studio.resolution') }}</span>
                  <select v-model="resolution" class="input" :disabled="busy">
                    <option v-for="value in resolutions" :key="value">{{ value }}</option>
                  </select>
                </label>
                <label class="studio-field">
                  <span class="studio-sublabel">{{ t('studio.duration') }}</span>
                  <select v-model.number="duration" class="input" :disabled="busy">
                    <option v-for="value in durations" :key="value" :value="value">{{ t('studio.seconds', { value }) }}</option>
                  </select>
                </label>
                <label class="studio-field">
                  <span class="studio-sublabel">{{ t('studio.aspectRatio') }}</span>
                  <select v-model="ratio" class="input" :disabled="busy">
                    <option v-for="value in ratios" :key="value">{{ value }}</option>
                  </select>
                </label>
              </div>
              <div v-if="videoControls" class="studio-segmented" role="group" :aria-label="t('studio.params')">
                <button
                  v-for="kind in videoModes"
                  :key="kind"
                  type="button"
                  :class="{ 'is-active': videoMode === kind }"
                  :aria-pressed="videoMode === kind"
                  :disabled="busy"
                  @click="videoMode = kind"
                >
                  {{ t(`studio.${kind}`) }}
                </button>
              </div>
              <p v-else class="studio-hint">{{ t('studio.paramsPreset') }}</p>
              <div v-if="seedance && videoMode === 'videoReference'" class="grid gap-2">
                <label class="studio-field">
                  <span class="studio-sublabel">{{ t('studio.referenceVideoURL') }}</span>
                  <input v-model.trim="videoURL" class="input" type="url" placeholder="https://…" required :disabled="busy" />
                </label>
                <label v-if="discount" class="studio-field">
                  <span class="studio-sublabel">{{ t('studio.referenceSeconds') }}</span>
                  <input v-model.number="referenceSeconds" class="input" type="number" min="0.01" max="3600" step="any" required :disabled="busy" />
                </label>
              </div>
            </template>
            <p v-else class="studio-hint">{{ t('studio.paramsDefault') }}</p>
          </template>

          <template v-else>
            <div v-if="geminiImage" class="studio-grid-2">
              <label class="studio-field">
                <span class="studio-sublabel">{{ t('studio.resolution') }}</span>
                <select v-model="geminiSize" class="input" :disabled="busy">
                  <option value="">{{ t('studio.automatic') }}</option>
                  <option v-for="size in ['1K', '2K', '4K']" :key="size">{{ size }}</option>
                </select>
              </label>
              <label class="studio-field">
                <span class="studio-sublabel">{{ t('studio.aspectRatio') }}</span>
                <select v-model="geminiRatio" class="input" :disabled="busy">
                  <option value="">{{ t('studio.automatic') }}</option>
                  <option v-for="value in ['1:1', '16:9', '9:16', '4:3', '3:4']" :key="value">{{ value }}</option>
                </select>
              </label>
            </div>
            <div v-else-if="seedreamImage" class="studio-grid-3">
              <label class="studio-field">
                <span class="studio-sublabel">{{ t('studio.aspectRatio') }}</span>
                <select v-model="seedreamRatio" class="input" :disabled="busy">
                  <option v-for="value in ['1:1', '16:9', '9:16', '4:3', '3:4', '3:2', '2:3', '21:9']" :key="value">{{ value }}</option>
                </select>
              </label>
              <label class="studio-field">
                <span class="studio-sublabel">{{ t('studio.resolution') }}</span>
                <select v-model="seedreamResolution" class="input" :disabled="busy">
                  <option>1K</option><option>2K</option>
                </select>
              </label>
              <label class="studio-field">
                <span class="studio-sublabel">{{ t('studio.imageCount') }}</span>
                <select v-model.number="seedreamCount" class="input" :disabled="busy">
                  <option v-for="n in 4" :key="n" :value="n">{{ n }}</option>
                </select>
              </label>
            </div>
            <template v-else-if="imageControls || !model.trim()">
              <div class="studio-grid-3">
                <label class="studio-field">
                  <span class="studio-sublabel">{{ t('studio.imageSize') }}</span>
                  <select v-model="imageSize" class="input" :disabled="busy">
                    <option value="">{{ t('studio.automatic') }}</option>
                    <option value="1024x1024">1:1</option>
                    <option value="1536x1024">3:2</option>
                    <option value="1024x1536">2:3</option>
                  </select>
                </label>
                <label v-if="gptImage || !model.trim()" class="studio-field">
                  <span class="studio-sublabel">{{ t('studio.quality') }}</span>
                  <select v-model="imageQuality" class="input" :disabled="busy">
                    <option value="">{{ t('studio.automatic') }}</option>
                    <option value="low">{{ t('studio.low') }}</option>
                    <option value="medium">{{ t('studio.medium') }}</option>
                    <option value="high">{{ t('studio.high') }}</option>
                  </select>
                </label>
                <label class="studio-field">
                  <span class="studio-sublabel">{{ t('studio.imageCount') }}</span>
                  <select v-model.number="imageCount" class="input" :disabled="busy">
                    <option v-for="n in 3" :key="n" :value="n">{{ n }}</option>
                  </select>
                </label>
              </div>
              <p v-if="!model.trim()" class="studio-hint">{{ t('studio.paramsPreset') }}</p>
            </template>
            <p v-else class="studio-hint">{{ t('studio.paramsDefault') }}</p>
          </template>
        </fieldset>

        <!-- 参考图 -->
        <div v-if="supportsReferences" class="studio-field">
          <span class="studio-label studio-label-row">
            {{ t('studio.referenceImage') }}
            <span v-if="showReferences" class="studio-count">{{ references.length }} / {{ referenceLimit }}</span>
          </span>
          <button
            type="button"
            class="studio-drop"
            :disabled="busy || attaching || (showReferences && references.length >= referenceLimit)"
            @click="picker?.click()"
          >
            <span class="studio-drop-icon" aria-hidden="true">＋</span>
            <span class="min-w-0 text-left">
              <strong>{{ t(mode === 'image' ? 'studio.addImages' : 'studio.addFirstFrame') }}</strong>
              <small>{{ t('studio.imageDropHint') }}</small>
            </span>
          </button>
          <input ref="picker" type="file" hidden :multiple="mode === 'image'" :accept="referenceFileTypes" @change="selectFiles" />
          <div v-if="showReferences && references.length" class="studio-thumbs">
            <div v-for="(image, index) in references" :key="index" class="studio-thumb">
              <img :src="image" :alt="t('studio.referenceImage')" />
              <button v-if="seedreamImage" type="button" class="studio-link text-[11px]" :disabled="busy" @click="mentionReference(index)">@{{ t('studio.referenceImage') }}{{ index + 1 }}</button>
              <button
                type="button"
                class="studio-thumb-remove"
                :aria-label="t('studio.clearRef')"
                :disabled="busy || attaching"
                @click="references.splice(index, 1)"
              >×</button>
            </div>
          </div>
        </div>

        <label v-if="mode === 'image' && !batch && reusableImage && !references.length" class="studio-option">
          <input v-model="withContext" type="checkbox" :disabled="busy" />
          <span>{{ t('studio.usePrevious') }}</span>
        </label>
        <label v-if="mode === 'video' && visible.length" class="studio-option">
          <input v-model="withContext" type="checkbox" :disabled="busy" />
          <span>{{ t('studio.continueVideo') }}</span>
        </label>

        <!-- 提示词 -->
        <label class="studio-field">
          <span class="studio-label studio-label-row">
            {{ t(batch ? 'studio.batchPrompt' : 'studio.prompt') }}
            <span v-if="batch" class="studio-count" :class="{ 'is-over': batchLines.length > batchLimit }">{{ t('studio.batchLines', { count: batchLines.length, limit: batchLimit }) }}</span>
            <span v-else class="studio-count">{{ prompt.length }} / 12000</span>
          </span>
          <textarea
            v-model="prompt"
            required
            maxlength="12000"
            rows="5"
            class="input studio-prompt"
            :aria-label="t('studio.prompt')"
            :placeholder="t(batch ? 'studio.batchPlaceholder' : mode === 'image' ? 'studio.emptyImage' : 'studio.emptyVideo')"
            :disabled="busy || loading"
            @keydown="batch || promptKeydown($event)"
          />
        </label>
        <p v-if="batch && batchLines.length > batchLimit" role="alert" class="studio-error">{{ t('studio.batchTooMany', { limit: batchLimit }) }}</p>
        <p v-else-if="batch" class="studio-hint">{{ batchHint }}</p>

        <div v-if="seedreamImage && /[@＠]$/.test(prompt) && references.length" class="flex flex-wrap gap-2" :aria-label="t('studio.referenceImage')">
          <button v-for="(src, index) in references" :key="index" class="btn btn-secondary btn-sm" type="button" @click="mentionReference(index)">
            <img :src="src" alt="" class="h-6 w-6 rounded object-cover" />{{ t('studio.referenceImage') }}{{ index + 1 }}
          </button>
        </div>

        <p v-if="error || invalidSeedreamReference" role="alert" class="studio-error">
          {{ error || t('studio.seedreamReferenceFormat') }}
        </p>

        <button type="submit" class="studio-submit" :disabled="batch ? !canSendBatch : !canSend">
          <template v-if="batchProgress">{{ t('studio.batchSubmitting', batchProgress) }}</template>
          <template v-else-if="batch && !busy">{{
            t('studio.batchSubmit', { count: batchLines.length, images: batchLines.length * batchImagesPerLine })
          }}</template>
          <template v-else>{{ t(busy ? 'studio.sending' : mode === 'video' ? 'studio.generateVideo' : 'studio.send') }}</template>
        </button>

        <section class="studio-billing" :aria-label="t('studio.billingTitle')">
          <h3>{{ t('studio.billingTitle') }}</h3>
          <p>{{ t(mode === 'video' ? 'studio.billing' : 'studio.groupBilling') }}{{ mode === 'video' && discount ? ' ' + t('studio.estimatedVideo') : '' }}</p>
          <div class="studio-chips">
            <span>{{ t('studio.billingGroup') }}</span>
            <span>{{ t('studio.billingLocal') }}</span>
          </div>
        </section>
      </form>
    </aside>

    <!-- 右侧：结果预览 -->
    <div class="studio-panel studio-stage">
      <header class="studio-stage-head">
        <p class="studio-status" role="status">
          <span
            class="studio-status-dot"
            :class="{ 'is-busy': busy || visible.some((turn) => turn.status === 'pending' || turn.status === 'sending') }"
            aria-hidden="true"
          ></span>
          {{
            batchProgress
              ? t('studio.batchSubmitting', batchProgress)
              : busy || visible.some((turn) => turn.status === 'pending' || turn.status === 'sending')
              ? t('studio.generatingNow')
              : visible.length
                ? t('studio.turnCount', { count: visible.length })
                : t('studio.waiting')
          }}
        </p>
        <div class="studio-stage-tools">
          <select v-model="thread" class="input studio-thread-select" :aria-label="t('studio.thread')" :disabled="busy">
            <option v-for="id in threads" :key="id" :value="id">{{ threadTitle(id) }}</option>
          </select>
          <button type="button" class="studio-tool" :disabled="busy" @click="newThread">＋ {{ t('studio.newChat') }}</button>
          <button
            v-if="failedTurns.length"
            type="button"
            class="studio-tool"
            :disabled="busy || removingFailed || failedTurns.some((turn) => checking.has(turn.id))"
            @click="requestFailedRemoval(failedTurns)"
          >
            {{ t('studio.clearFailed') }}
          </button>
        </div>
      </header>

      <div ref="transcript" class="studio-transcript" @scroll="trackScroll">
        <div v-if="!visible.length" class="studio-canvas">
          <div class="studio-canvas-card">
            <span class="studio-canvas-mark" aria-hidden="true">{{ mode === 'image' ? '◇' : '▷' }}</span>
            <h2>{{ t(mode === 'image' ? 'studio.imageWelcome' : 'studio.videoWelcome') }}</h2>
            <p>{{ t('studio.previewEmpty') }}</p>
            <div class="studio-ideas">
              <button v-for="idea in ideas" :key="idea" type="button" :disabled="busy" @click="prompt = t(`studio.${idea}Prompt`)">
                {{ t(`studio.${idea}`) }}
              </button>
            </div>
          </div>
          <span class="studio-spec" aria-hidden="true">
            <template v-if="mode === 'video'">{{ t('studio.seconds', { value: duration }) }} · {{ resolution }} · {{ ratio }}</template>
            <template v-else-if="geminiImage">{{ geminiSize || t('studio.automatic') }} · {{ geminiRatio || t('studio.automatic') }}</template>
            <template v-else-if="seedreamImage">{{ seedreamRatio }} · {{ seedreamResolution }} · ×{{ seedreamCount }}</template>
            <template v-else>{{ imageSize ? imageSize.replace('x', '×') : t('studio.automatic') }} · ×{{ imageCount }}</template>
          </span>
        </div>

        <div v-else class="studio-results">
          <article v-for="turn in listTurns" :key="turn.id" class="studio-turn">
            <div class="flex flex-wrap items-start justify-between gap-2">
              <p class="studio-turn-prompt">{{ turn.prompt }}</p>
              <button
                v-if="turn.status === 'failed'"
                type="button"
                class="studio-tool"
                :disabled="busy || removingFailed || checking.has(turn.id)"
                @click="requestFailedRemoval([turn])"
              >
                {{ t('studio.removeFailed') }}
              </button>
            </div>
            <p class="studio-turn-meta">
              <span class="studio-model-chip">{{ turn.model }}</span>
              <span class="studio-state" :class="`is-${turn.status}`">{{ t(`studio.${turn.submissionState || turn.status}`) }}</span>
            </p>
            <p v-if="turn.task?.startsWith('studio-')" class="break-all text-xs text-gray-500">{{ t('studio.submissionID') }} {{ turn.task }}</p>
            <p v-if="turn.released" class="studio-error">{{ t('studio.released') }}</p>
            <p v-if="turn.error" class="studio-error">
              {{ turn.imageSaveFailed ? t(turn.refunded ? 'studio.imageRefundSuccess' : 'studio.imageRefundPending') : turn.error }}
              <span v-if="turn.refunded" class="ml-1 rounded bg-emerald-100 px-1.5 py-0.5 text-xs text-emerald-800 dark:bg-emerald-900 dark:text-emerald-200">{{ t('studio.refunded') }}</span>
            </p>
            <div v-if="turn.references?.length" class="flex flex-wrap items-center gap-2 text-xs text-gray-500">
              <span>{{ t('studio.usedReferences') }}</span>
              <img v-for="(src, index) in turn.references" :key="index" :src="src" :alt="`${t('studio.referenceImage')} ${index + 1}`" class="h-9 w-9 rounded-lg object-cover" referrerpolicy="no-referrer" />
              <button type="button" class="studio-tool" :disabled="busy || attaching" @click="references = [...turn.references]">{{ t('studio.reuseReferences') }}</button>
            </div>
            <div v-if="(turn.images || (turn.image ? [turn.image] : [])).length" class="studio-images">
              <figure v-for="(image, index) in turn.images || (turn.image ? [turn.image] : [])" :key="index">
                <img :src="image" :alt="t('studio.imageResult')" referrerpolicy="no-referrer" />
                <figcaption>
                  <a :href="image" :download="safeRemote(image) ? undefined : `image-${index + 1}`" target="_blank" rel="noopener noreferrer" class="studio-link">{{ t(safeRemote(image) ? 'studio.openOriginalImage' : 'studio.download') }}</a>
                </figcaption>
              </figure>
            </div>
            <button
              v-if="turn.status === 'pending'"
              type="button"
              class="studio-tool"
              :disabled="checking.has(turn.id)"
              @click="poll(turn)"
            >
              {{ t('studio.poll') }}
            </button>
            <template v-if="mode === 'video' && turn.task && turn.status === 'ready'">
              <button
                v-if="!videos[turn.id]"
                type="button"
                class="studio-tool"
                :disabled="checking.has(turn.id)"
                @click="preview(turn)"
              >
                {{ t('studio.preview') }}
              </button>
              <template v-else
                ><video
                  controls
                  preload="metadata"
                  :src="videos[turn.id].url"
                  class="studio-video"
                /><a
                  class="studio-tool w-fit"
                  :href="videos[turn.id].url"
                  :download="
                    videos[turn.id].extension ? `video-${turn.id}.${videos[turn.id].extension}` : undefined
                  "
                  target="_blank"
                  rel="noopener noreferrer"
                  >{{ t(videos[turn.id].extension ? 'studio.download' : 'studio.originalVideo') }}</a
                ></template
              >
            </template>
          </article>
          <BatchGrid v-for="(rows, index) in batches" :key="rows[0].batch" :rows="rows" :number="index + 1" />
        </div>
      </div>
    </div>

    </template>

    <ConfirmDialog
      :show="confirmBatch"
      :title="t('studio.batchImage')"
      :message="t('studio.batchConfirm', { count: batchLines.length, images: batchLines.length * batchImagesPerLine })"
      :confirm-text="t('studio.batchStart')"
      @cancel="confirmBatch = false"
      @confirm="sendBatch"
    >
      <p class="studio-hint">{{ batchHint }}</p>
    </ConfirmDialog>

    <ConfirmDialog
      :show="!!failedRemoval"
      :title="t(failedRemoval?.length === 1 ? 'studio.removeFailed' : 'studio.clearFailed')"
      :message="t('studio.removeFailedHint')"
      :confirm-text="t('common.delete')"
      danger
      @cancel="failedRemoval = undefined"
      @confirm="removeFailed"
    />
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { createReusableTemplate, useEventListener, useMediaQuery, useResizeObserver } from '@vueuse/core'
import Icon from '@/components/icons/Icon.vue'
import ChatMobilePanel from './ChatMobilePanel.vue'
import ChatMobileHistory from './ChatMobileHistory.vue'
import { onBeforeRouteLeave, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { list } from '@/api/keys'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import type { ApiKey } from '@/types'
import { readItems, removeItems, saveItem, safeRemote, type Mode, type Turn } from './storage'
import BatchGrid from './BatchGrid.vue'
import StudioGroupPicker from './StudioGroupPicker.vue'
import { initialModel, studioModelMatches, type StudioGroup } from './studioGroup'
import { checkImage, checkVideo, generateImage, isGeminiRequest, runBatchImage, isGrokVideo, isSeedance, isSeedreamImage, isSeedreamReference, listModels, loadVideo, submitSeedreamImage, submitVideo, uploadedImage, videoReference } from './gateway'
const props = defineProps<{ owner: number; mode: Mode; batch?: boolean; allowBatchTasks?: boolean }>()
const route = useRoute(),
  { t } = useI18n()
const groupPicker = ref<InstanceType<typeof StudioGroupPicker>>()
const imageCatalog = ref<StudioGroup>()
async function generationKey() {
  if (key.value) return key.value
  const resolved = await groupPicker.value?.acquire()
  if (resolved && !lifetime.signal.aborted) {
    keys.value = [...keys.value.filter(k => k.id !== resolved.id), resolved]
    return resolved
  }
}
const keys = ref<ApiKey[]>([]),
  keyId = ref<number>(),
  key = computed(() => keys.value.find((k) => k.id === keyId.value))
// Keep the original key ID for polling previously submitted image tasks.
function selectImageKey(selected?: ApiKey) {
  if (selected) keys.value = [...keys.value.filter(k => k.id !== selected.id), selected]
  keyId.value = selected?.id
}
const turns = ref<Turn[]>([]),
  thread = ref<string>(crypto.randomUUID()),
  prompt = ref(''),
  model = ref(''),
  models = ref<string[]>([])
const visible = computed(() => turns.value.filter((turn) => turn.thread === thread.value))
const listTurns = computed(() => props.batch ? visible.value.filter(turn => !turn.batch) : visible.value)
const batches = computed(() => {
  const grouped = new Map<string, Turn[]>()
  if (props.batch) {
    for (const turn of visible.value) {
      if (!turn.batch) continue
      const rows = grouped.get(turn.batch) || []
      rows.push(turn)
      grouped.set(turn.batch, rows)
    }
  }
  return Array.from(grouped.values(), rows => rows.sort((a, b) => (a.batchIndex ?? 0) - (b.batchIndex ?? 0)))
})
const failedTurns = computed(() => visible.value.filter((turn) => turn.status === 'failed'))
const failedRemoval = ref<string[]>()
const removingFailed = ref(false)
const threads = computed(() => Array.from(new Set([thread.value, ...turns.value.map((turn) => turn.thread).reverse()])))
function threadTitle(id: string) {
  return turns.value.find((turn) => turn.thread === id)?.prompt.slice(0, 32) || t('studio.newChatName')
}
const lastImage = computed(() => [...visible.value].reverse().flatMap((turn) => turn.images || (turn.image ? [turn.image] : []))[0])
const withContext = ref(true)
const references = ref<string[]>([])
const picker = ref<HTMLInputElement>()
const attaching = ref(false)
const transcript = ref<HTMLElement>()
let following = true
function trackScroll() {
  const el = transcript.value
  if (el) following = el.scrollHeight - el.clientHeight - el.scrollTop < 64
}
watch(visible, async () => {
  await nextTick()
  if (following && transcript.value) transcript.value.scrollTop = transcript.value.scrollHeight
}, { deep: true })
const loading = ref(true)
const loaded = ref(false)
const busy = ref(false)
const modelWarning = ref(false)
const fetchingModels = ref(false)
const manualModel = ref(false)
const modelRefresh = ref(0)
const error = ref('')
const ideas = computed(() => props.mode === 'image' ? ['productPhoto', 'illustration', 'landscape'] : ['productShot', 'cinematic'])
const imageSize = ref('')
const geminiImage = computed(() => /image|banana/i.test(model.value) && (key.value?.group?.platform === 'gemini' || /^gemini-/i.test(model.value)))
const seedreamResolution = ref<'1K' | '2K'>('2K')
const seedreamRatio = ref('1:1')
const seedreamCount = ref(1)
const geminiSize = ref('')
const geminiRatio = ref('')
const imageQuality = ref('')
const imageCount = ref(1)
const gptImage = computed(() => /gpt-image/i.test(model.value))
const imageControls = computed(() => gptImage.value || /grok-imagine/i.test(model.value))
const seedance = computed(() => isSeedance(model.value))
const discount = computed(() => seedance.value && /-discount$/i.test(model.value))
const grok = computed(() => isGrokVideo(model.value))
const videoControls = computed(() => seedance.value || grok.value)
const resolutions = computed(() => discount.value ? ['720p', '1080p'] : ['480p', '720p'])
const durations = computed(() => {
  const max = discount.value && /2\.5/.test(model.value) ? 30 : seedance.value ? 15 : 10
  const min = seedance.value ? 4 : 1
  return Array.from({ length: max - min + 1 }, (_, i) => min + i)
})
const ratios = computed(() => discount.value ? ['16:9', '9:16'] : ['16:9', '9:16', '1:1', '4:3', '3:4'])
const resolution = ref('720p'), duration = ref(5), ratio = ref('16:9')
const videoMode = ref<'textVideo' | 'firstFrame' | 'videoReference'>('textVideo')
const videoModes = computed(() => seedance.value
  ? (['textVideo', 'firstFrame', 'videoReference'] as const)
  : (['textVideo', 'firstFrame'] as const))
const videoURL = ref('')
const referenceSeconds = ref<number | string>('')
const seedreamImage = computed(() => props.mode === 'image' && isSeedreamImage(model.value))
const supportsReferences = computed(() =>
  props.mode === 'image' || (videoControls.value && videoMode.value !== 'videoReference')
)
const showReferences = computed(() => props.mode === 'image' || videoMode.value === 'firstFrame')
const referenceFileTypes = computed(() => seedreamImage.value
  ? 'image/png,image/jpeg,image/webp'
  : 'image/png,image/jpeg,image/webp,image/gif')
const invalidSeedreamReference = computed(() => seedreamImage.value && !references.value.every(isSeedreamReference))
const reusableImage = computed(() => seedreamImage.value && !isSeedreamReference(lastImage.value) ? undefined : lastImage.value)
const referenceLimit = computed(() => props.mode === 'image' ? 3 : 1)
const canSend = computed(() => {
  if (!loaded.value || loading.value || fetchingModels.value || busy.value || removingFailed.value || attaching.value || (!key.value && !imageCatalog.value) || !prompt.value.trim() || !model.value.trim()) return false
  if (invalidSeedreamReference.value) return false
  if (props.mode !== 'video' || !videoControls.value) return true
  if (videoMode.value === 'firstFrame') return references.value.length === 1
  if (videoMode.value !== 'videoReference') return true
  const seconds = Number(referenceSeconds.value)
  return safeRemote(videoURL.value) && (!discount.value || (seconds > 0 && seconds <= 3600))
})
watch(model, () => {
  videoMode.value = 'textVideo'
  if (!resolutions.value.includes(resolution.value)) resolution.value = '720p'
  if (!durations.value.includes(duration.value)) duration.value = 5
  if (!ratios.value.includes(ratio.value)) ratio.value = '16:9'
})
function toggleModel() {
  manualModel.value = !manualModel.value
  if (!manualModel.value && !models.value.includes(model.value)) model.value = models.value[0] || ''
}
function mentionReference(index: number) {
  prompt.value = prompt.value.replace(/[@＠]$/, '') + `@${t('studio.referenceImage')}${index + 1} `
}
function promptKeydown(event: KeyboardEvent) {
  if (event.key !== 'Enter' || event.shiftKey || event.isComposing || event.keyCode === 229) return
  event.preventDefault()
  void send()
}
const videos = ref<Record<string, { url: string; extension?: string }>>({}),
  checking = ref(new Set<string>())
// Mobile presentation only. The desktop form and mobile composer share the same draft and actions.
const desktop = useMediaQuery('(min-width: 1024px)')
const mobile = computed(() => !desktop.value)
const [DefineSettings, MobileSettings] = createReusableTemplate()
const panel = ref<'drawer' | 'sheet' | null>(null)
const input = ref<HTMLTextAreaElement>()
const viewport = ref<Record<string, string>>({})
const groupName = computed(() => imageCatalog.value?.name || key.value?.group?.name || key.value?.name ||
  t(props.mode === 'image' ? 'studio.selectImageGroup' : 'studio.selectModelGroup'))
const imageRatios: Record<string, string> = { '1024x1024': '1:1', '1536x1024': '3:2', '1024x1536': '2:3' }
const resultImages = (turn: Turn) => turn.images || (turn.image ? [turn.image] : [])
const newDisabled = computed(() => busy.value || !visible.value.length)
const created = new Map<string, number>()
// readItems supplies timestamps for stored turns; new batches append several at once.
watch(() => turns.value.length, (count, previous) => {
  for (let i = previous; i < count; i++) {
    const id = turns.value[i].id
    if (!created.has(id)) created.set(id, Date.now())
  }
})
const historyItems = computed(() => {
  const first = new Map<string, Turn>()
  for (const turn of turns.value) if (!first.has(turn.thread)) first.set(turn.thread, turn)
  return Array.from(first, ([id, turn]) => ({
    id, title: turn.prompt.slice(0, 32) || t('studio.newChatName'), at: created.get(turn.id) ?? 0
  })).reverse()
})
async function startChat() {
  if (newDisabled.value) return
  panel.value = null
  newThread()
  await nextTick()
  if (transcript.value) transcript.value.scrollTop = 0
  input.value?.focus({ preventScroll: true })
}
const deletingThread = ref<string>()
async function deleteThread() {
  const id = deletingThread.value
  deletingThread.value = undefined
  if (!id || busy.value || removingFailed.value) return
  const rows = turns.value.filter(turn => turn.thread === id)
  if (rows.some(turn => checking.value.has(turn.id))) {
    error.value = t('studio.mobileChecking')
    return
  }
  removingFailed.value = true
  error.value = ''
  try {
    await removeItems(props.owner, props.mode, rows.map(turn => turn.id))
    for (const turn of rows) {
      const url = videos.value[turn.id]?.url
      if (url?.startsWith('blob:')) URL.revokeObjectURL(url)
      delete videos.value[turn.id]
      delete videoSpecs.value[turn.id]
      created.delete(turn.id)
    }
    turns.value = turns.value.filter(turn => turn.thread !== id)
    if (thread.value === id) newThread()
  } catch {
    error.value = t('studio.storageError')
  } finally {
    removingFailed.value = false
  }
}
// Turn does not persist video settings. Never label an old result with today's draft settings.
const videoSpecs = ref<Record<string, string>>({})
watch(() => turns.value.at(-1), turn => {
  if (turn?.status === 'sending' && props.mode === 'video' && videoControls.value) {
    videoSpecs.value[turn.id] = `${t('studio.seconds', { value: duration.value })} · ${resolution.value}`
  }
})
function readVideoSpec(id: string, event: Event) {
  const video = event.target as HTMLVideoElement
  const size = Math.min(video.videoWidth, video.videoHeight)
  if (size && Number.isFinite(video.duration)) {
    videoSpecs.value[id] = `${t('studio.seconds', { value: Math.round(video.duration * 10) / 10 })} · ${size}p`
  }
}
function followMedia() {
  const el = transcript.value
  if (mobile.value && following && el) el.scrollTop = el.scrollHeight
}
function resizeInput() {
  const el = input.value
  if (!el) return
  el.style.height = ''
  if (prompt.value) el.style.height = `${el.scrollHeight}px`
}
function measureViewport() {
  if (!mobile.value) return
  const vv = window.visualViewport
  if (vv?.scale === 1) viewport.value = { '--chat-height': `${vv.height}px`, '--chat-top': `${vv.offsetTop}px` }
  resizeInput()
}
// Close only after navigation commits; closing on click can pop the new batch route.
watch(() => props.batch, () => { panel.value = null })
watch(mobile, () => {
  panel.value = null
  deletingThread.value = undefined
  measureViewport()
}, { flush: 'post' })
watch(prompt, resizeInput, { flush: 'post' })
useEventListener(window.visualViewport, 'resize', measureViewport)
useEventListener(window.visualViewport, 'scroll', measureViewport)
useResizeObserver(transcript, followMedia)
onMounted(measureViewport)

const lifetime = new AbortController()
let timer: ReturnType<typeof setInterval> | undefined
const message = (e: unknown) => (e instanceof Error ? e.message : t('studio.error'))
function requestFailedRemoval(records: Turn[]) {
  failedRemoval.value = records.map((record) => record.id)
}
async function removeFailed() {
  if (!failedRemoval.value || removingFailed.value || busy.value) return
  const selected = new Set(failedRemoval.value)
  failedRemoval.value = undefined
  const ids = failedTurns.value
    .filter((turn) => selected.has(turn.id) && !checking.value.has(turn.id))
    .map((turn) => turn.id)
  if (!ids.length) return
  removingFailed.value = true
  error.value = ''
  try {
    await removeItems(props.owner, props.mode, ids)
    const removed = new Set(ids)
    turns.value = turns.value.filter((turn) => !removed.has(turn.id))
  } catch {
    error.value = t('studio.storageError')
  } finally {
    removingFailed.value = false
  }
}
function newThread() {
  thread.value = crypto.randomUUID()
}
watch(thread, () => {
  prompt.value = ''
  references.value = props.mode === 'image'
    ? [...(turns.value.filter(turn => turn.thread === thread.value).at(-1)?.references || [])]
    : []
  videoURL.value = ''
  referenceSeconds.value = ''
  withContext.value = true
  following = true
})
watch([key, modelRefresh, imageCatalog], async ([selected, refresh, catalog], [previous, lastRefresh, lastCatalog], cleanup) => {
  // Resolving a key on the first mobile send isn't a change of catalog or model.
  if (mobile.value && catalog && catalog === lastCatalog && refresh === lastRefresh && selected) return
  const request = new AbortController()
  cleanup(() => request.abort())
  const current = previous?.id === selected?.id ? model.value : ''
  models.value = []
  model.value = current
  modelWarning.value = false
  fetchingModels.value = !!selected && !(mobile.value && catalog)
  manualModel.value = false
  if (catalog) {
    models.value = catalog.catalogModels
    model.value = initialModel(catalog, 'image')
    return
  }
  if (!selected) return
  try {
    const ids = await listModels(selected.key, request.signal, selected.group?.platform)
    if (request.signal.aborted) return
    models.value = ids.filter(id => props.mode === 'video'
      ? /video|seedance|hailuo|veo/i.test(id)
      : studioModelMatches(id, 'image'))
    manualModel.value = !models.value.length
    model.value = models.value.includes(current) ? current : models.value[0] || current
  } catch {
    if (!request.signal.aborted) {
      modelWarning.value = true
      manualModel.value = true
    }
  } finally {
    if (!request.signal.aborted) fetchingModels.value = false
  }
})
async function save(turn: Turn) {
  try {
    await saveItem(props.owner, props.mode, turn)
    return true
  } catch {
    error.value = t('studio.storageError')
    return false
  }
}
onMounted(async () => {
  try {
    turns.value = (await readItems<Turn>(props.owner, props.mode, created)) || []
    const requested = route.query.thread
    thread.value =
      turns.value.find((turn) => turn.thread === requested)?.thread ||
      turns.value[turns.value.length - 1]?.thread ||
      thread.value
    loaded.value = true
    for (const turn of turns.value) {
      if (turn.status === 'sending' && turn.task?.startsWith('studio-')) {
        turn.status = 'pending'
        turn.submissionState = 'unconfirmed'
      } else if (turn.status === 'sending') {
        turn.status = 'failed'
        turn.error = t('studio.interrupted')
      }
    }
    if (props.mode === 'video' || turns.value.some(turn => turn.status === 'pending' && turn.imageTask)) {
      for (let page = 1; !lifetime.signal.aborted; page++) {
        const data = await list(page, 100, { status: 'active' }, { signal: lifetime.signal })
        keys.value.push(...data.items.filter((k) => k.status === 'active'))
        if (page >= data.pages || !data.items.length) break
      }
      if (props.mode === 'video') keyId.value = keys.value[0]?.id
    }
    if (!lifetime.signal.aborted) {
      pollVisible()
      timer = setInterval(pollVisible, 6000)
    }
  } catch (e) {
    if (!lifetime.signal.aborted) error.value = message(e)
  } finally {
    loading.value = false
  }
})
onBeforeUnmount(() => {
  lifetime.abort()
  clearInterval(timer)
  Object.values(videos.value).forEach((url) => URL.revokeObjectURL(url.url))
})
function selectFiles(event: Event) {
  const input = event.target as HTMLInputElement
  const files = Array.from(input.files || [])
  input.value = ''
  void attachFiles(files)
}
function pasteFiles(event: ClipboardEvent) {
  if (!supportsReferences.value || !event.clipboardData?.files.length) return
  event.preventDefault()
  void attachFiles(event.clipboardData.files)
}
async function attachFiles(files?: ArrayLike<File>) {
  if (!files?.length || !supportsReferences.value || busy.value || attaching.value) return
  const video = props.mode === 'video'
  const available = video ? 1 : referenceLimit.value - references.value.length
  if (available < 1) return
  const selected = Array.from(files).slice(0, available)
  const acceptedTypes = referenceFileTypes.value.split(',')
  if (selected.some((file) => !acceptedTypes.includes(file.type))) {
    error.value = t(seedreamImage.value ? 'studio.seedreamReferenceFormat' : 'studio.imageFile')
    return
  }
  const activeThread = thread.value
  const activeModel = model.value
  const kind = videoMode.value
  const stillActive = () => activeThread === thread.value && activeModel === model.value &&
    kind === videoMode.value && !lifetime.signal.aborted
  attaching.value = true
  error.value = ''
  try {
    const imported = await Promise.all(selected.map(video && seedance.value ? videoReference : uploadedImage))
    if (!stillActive()) return
    if (video) {
      references.value = imported
      videoMode.value = 'firstFrame'
    } else {
      references.value.push(...imported)
    }
  } catch {
    if (stillActive()) error.value = t(seedreamImage.value ? 'studio.seedreamReferenceFormat' : 'studio.imageFile')
  } finally {
    attaching.value = false
  }
}
function imageRequestOptions(selected: ApiKey) {
  return {
    platform: selected.group?.platform,
    // Media2 supports returning image bytes so saved Nano Banana turns survive URL expiry.
    inlineDelivery: geminiImage.value && selected.group_id === 20,
    ...(geminiImage.value && (geminiSize.value || geminiRatio.value) ? {
      imageConfig: { imageSize: geminiSize.value || undefined, aspectRatio: geminiRatio.value || undefined }
    } : {}),
    ...(imageControls.value ? { size: imageSize.value, quality: gptImage.value ? imageQuality.value : undefined, count: imageCount.value } : {})
  }
}
function seedreamRequestOptions() {
  return { resolution: seedreamResolution.value, ratio: seedreamRatio.value, count: seedreamCount.value }
}
/** Resolves @参考图N mentions for Seedream; undefined when a mention has no matching reference. */
function seedreamRequestPrompt(text: string, inputs: readonly string[]) {
  const mentions = /[@＠](?:参考图|reference(?: image)?)([0-9]*)/gi
  if ([...text.matchAll(mentions)].some(match => !inputs.length || (match[1] && (+match[1] < 1 || +match[1] > inputs.length)))) return undefined
  return text.replace(mentions, (_, number) => number ? `图${number}` : (inputs.length === 1 ? '图1' : '参考图片'))
}

// Batch mode (image studio only): one prompt per line, each sent through the same
// single-image request as send(), at most batchConcurrency at a time.
const batchLimit = 20
const batchConcurrency = 3
const batchLines = computed(() => prompt.value.split(/\r?\n/).map((line) => line.trim()).filter(Boolean))
const batchImagesPerLine = computed(() => seedreamImage.value ? seedreamCount.value : imageControls.value ? imageCount.value : 1)
const batchProgress = ref<{ done: number; total: number }>()
const canSendBatch = computed(() =>
  props.batch === true && props.mode === 'image' && canSend.value && batchLines.value.length <= batchLimit
)
const confirmBatch = ref(false)
const batchSession = ref({ unavailable: false })
const batchHint = computed(() => {
  if (!seedreamImage.value) {
    if (isGeminiRequest(model.value, key.value?.group?.platform)) return t('studio.batchNote', { concurrency: batchConcurrency })
    if (batchSession.value.unavailable) return t('studio.batchFallback')
  }
  return t('studio.batchBackground')
})
function requestBatch() {
  if (canSendBatch.value) confirmBatch.value = true
}
const inFlight = computed(() => !!batchProgress.value && batchProgress.value.done < batchProgress.value.total)
function warnBeforeUnload(event: BeforeUnloadEvent) {
  if (!inFlight.value) return
  event.preventDefault()
  event.returnValue = true
}
watch(inFlight, active => {
  if (active) window.addEventListener('beforeunload', warnBeforeUnload)
  else window.removeEventListener('beforeunload', warnBeforeUnload)
}, { flush: 'sync' })
onBeforeUnmount(() => window.removeEventListener('beforeunload', warnBeforeUnload))
onBeforeRouteLeave(() => !inFlight.value || window.confirm(t('studio.batchLeave')))

async function generateBatchLine(selected: ApiKey, turn: Turn, previous: string[] | undefined) {
  const seedream = isSeedreamImage(turn.model)
  turn.batchState = 'generating'
  try {
    const requestPrompt = seedream ? seedreamRequestPrompt(turn.prompt, previous || []) : turn.prompt
    if (requestPrompt === undefined) throw new Error(t('studio.missingReference'))
    if (!(await save(turn))) throw new Error(t('studio.storageError'))
    if (lifetime.signal.aborted) return
    if (seedream) {
      turn.imageTask = await submitSeedreamImage(selected.key, turn.model, requestPrompt, previous, lifetime.signal, seedreamRequestOptions())
      turn.status = 'pending'
    } else {
      const result = await runBatchImage(batchSession.value, selected.key, turn.model, requestPrompt, previous, lifetime.signal, imageRequestOptions(selected))
      Object.assign(turn, result)
    }
    if (turn.imageTask) turn.batchState = 'submitted'
  } catch (e) {
    if (lifetime.signal.aborted) return
    turn.status = 'failed'
    turn.error = message(e)
  } finally {
    if (batchProgress.value) batchProgress.value.done++
    if (!lifetime.signal.aborted || turn.imageTask) await save(turn)
  }
}
let latestBatch: string | undefined
let retryText = ''
function updateRetryLines(batch: string) {
  // Never replace a draft the user has started while waiting for a result.
  if (batch !== latestBatch || !props.batch || prompt.value !== retryText) return
  retryText = visible.value.filter(row => row.batch === batch && row.status === 'failed').map(row => row.prompt).join('\n')
  prompt.value = retryText
}
async function sendBatch() {
  if (!confirmBatch.value) return
  confirmBatch.value = false
  if (!canSendBatch.value) return
  const modelId = model.value.trim(), lines = [...batchLines.value]
  busy.value = true
  const selected = await generationKey()
  if (!selected || lifetime.signal.aborted) { busy.value = false; return }
  following = true
  error.value = ''
  const previous = references.value.length ? [...references.value] : undefined
  const batch = crypto.randomUUID()
  latestBatch = batch
  retryText = prompt.value
  const start = turns.value.length
  for (const [index, text] of lines.entries()) {
    turns.value.push({
      id: crypto.randomUUID(), thread: thread.value, keyId: selected.id, model: modelId, prompt: text,
      ...(isSeedreamImage(modelId) && previous ? { references: [...previous] } : {}),
      batch, batchIndex: index + 1, batchState: 'queued', status: 'sending'
    })
  }
  const rows = turns.value.slice(start)
  batchProgress.value = { done: 0, total: rows.length }
  let next = 0
  const worker = async () => {
    while (next < rows.length && !lifetime.signal.aborted) {
      await generateBatchLine(selected, rows[next++], previous)
    }
  }
  try {
    await Promise.all(Array.from({ length: Math.min(batchConcurrency, rows.length) }, worker))
  } finally {
    if (!lifetime.signal.aborted) {
      retryText = rows.filter(row => row.status === 'failed').map(row => row.prompt).join('\n')
      prompt.value = retryText
    }
    batchProgress.value = undefined
    busy.value = false
  }
}
async function send() {
  const text = prompt.value.trim(), modelId = model.value.trim()
  if (!canSend.value) return
  busy.value = true
  following = true
  error.value = ''
  const previous = references.value.length
    ? [...references.value]
    : (withContext.value ? reusableImage.value : undefined)
  let requestPrompt = text
  if (seedreamImage.value) {
    const inputs = typeof previous === 'string' ? [previous] : previous || []
    const mentions = /[@＠](?:参考图|reference(?: image)?)([0-9]*)/gi
    if ([...text.matchAll(mentions)].some(match => !inputs.length || (match[1] && (+match[1] < 1 || +match[1] > inputs.length)))) {
      error.value = t('studio.missingReference'); busy.value = false; return
    }
    requestPrompt = text.replace(mentions, (_, number) => number ? `图${number}` : (inputs.length === 1 ? '图1' : '参考图片'))
  }
  const selected = await generationKey()
  if (!selected || lifetime.signal.aborted) { busy.value = false; return }
  const videoOptions = {
    duration: duration.value, resolution: resolution.value, ratio: ratio.value,
    firstFrame: videoMode.value === 'firstFrame' ? references.value[0] : undefined,
    referenceVideo: videoMode.value === 'videoReference' ? videoURL.value : undefined,
    referenceSeconds: Number(referenceSeconds.value)
  }
  const context =
    withContext.value && props.mode === 'video'
      ? visible.value
          .filter((turn) => turn.status !== 'failed')
          .map((turn) => turn.prompt)
          .join('\n')
          .slice(-8000)
      : ''
  const id = crypto.randomUUID()
  turns.value.push({
    id,
    thread: thread.value,
    keyId: selected.id,
    model: modelId,
    prompt: text,
    ...(seedreamImage.value && previous ? { references: typeof previous === 'string' ? [previous] : [...previous] } : {}),
    ...(props.mode === 'video' && isSeedance(modelId) ? { task: `studio-${id}` } : {}),
    status: 'sending'
  })
  const turn = turns.value[turns.value.length - 1]
  if (!(await save(turn))) {
    turns.value.pop()
    busy.value = false
    return
  }
  try {
    if (props.mode === 'image' && isSeedreamImage(modelId)) {
      turn.imageTask = await submitSeedreamImage(selected.key, modelId, requestPrompt, previous, lifetime.signal, seedreamRequestOptions())
      turn.status = 'pending'
    } else if (props.mode === 'image') {
      turn.images = await generateImage(selected.key, modelId, text, previous, lifetime.signal, imageRequestOptions(selected))
      turn.status = 'ready'
    } else {
      turn.task = await submitVideo(
        selected.key,
        modelId,
        context ? `${context}\n${text}` : text,
        lifetime.signal,
        videoControls.value ? videoOptions : undefined,
        id
      )
      if (turn.task?.startsWith('studio-')) turn.submissionState = 'submitting'
      turn.status = 'pending'
    }
    prompt.value = ''
    if (!isSeedreamImage(modelId)) references.value = []
    videoURL.value = ''
    referenceSeconds.value = ''
  } catch (e) {
    if (!lifetime.signal.aborted) {
      const status = (e as { status?: number })?.status
      if (turn.task?.startsWith('studio-') && (!status || status === 408 || status >= 500)) {
        turn.status = 'pending'
        turn.submissionState = 'unconfirmed'
        prompt.value = ''
      } else {
        turn.status = 'failed'
        turn.task = undefined
        turn.error = message(e)
      }
    }
  } finally {
    if (!lifetime.signal.aborted) await save(turn)
    busy.value = false
  }
}
function pollVisible() {
  if (document.hidden) return
  for (const turn of visible.value) if (turn.status === 'pending' && (turn.imageTask || (turn.task && !turn.error))) void poll(turn)
}
async function poll(turn: Turn) {
  if ((!turn.task && !turn.imageTask) || checking.value.has(turn.id)) return
  const selected = keys.value.find((k) => k.id === turn.keyId)
  if (!selected) {
    turn.error = t('studio.keyMissing')
    return
  }
  checking.value.add(turn.id)
  try {
    const update = turn.imageTask
      ? await checkImage(selected.key, turn.imageTask, lifetime.signal)
      : await checkVideo(selected.key, turn, lifetime.signal)
    const local = turn.task?.startsWith('studio-')
    const prior = turn.submissionState
    Object.assign(turn, { error: undefined }, update)
    if (turn.batch && update.status === 'pending') turn.batchState = 'generating'
    if (turn.batch && update.status === 'failed' && !busy.value) updateRetryLines(turn.batch)
    if (update.status !== 'pending' || (local && prior !== turn.submissionState)) await save(turn)
  } catch (e) {
    if (!lifetime.signal.aborted) {
      const status = (e as { status?: number } | null)?.status
      if (turn.task?.startsWith('studio-') && (!status || status >= 500 || status === 404)) {
        turn.submissionState = 'unconfirmed'
        turn.error = status === 404 ? t('studio.localMissing') : undefined
        await save(turn)
      } else if (props.mode === 'image' && status === 404) {
        turn.status = 'failed'
        turn.error = t('studio.imageTaskMissing')
        if (turn.batch && !busy.value) updateRetryLines(turn.batch)
        await save(turn)
      } else {
        turn.error = message(e)
      }
    }
  } finally {
    checking.value.delete(turn.id)
  }
}
async function preview(turn: Turn) {
  if (checking.value.has(turn.id)) return
  checking.value.add(turn.id)
  try {
    const selected = keys.value.find((k) => k.id === turn.keyId)
    if (!selected && !turn.remoteVideo) throw new Error(t('studio.keyMissing'))
    try {
      videos.value[turn.id] = await loadVideo(selected?.key || '', turn, lifetime.signal)
    } catch (failure) {
      if (!turn.remoteVideo || lifetime.signal.aborted) throw failure
      videos.value[turn.id] = { url: turn.remoteVideo }
    }
  } catch (e) {
    if (!lifetime.signal.aborted) error.value = message(e)
  } finally {
    checking.value.delete(turn.id)
  }
}
</script>

<style scoped>
/* Tokens: ink #14213d · hairline #e3e8f2 · field #f6f8fc · primary from Tailwind config */
.studio-workspace {
  --ink: #14213d;
  --line: #e3e8f2;
  --field: #f6f8fc;
  --muted: #5b6b84;
  display: grid;
  gap: 1.25rem;
  min-width: 0;
}
.studio-workspace:is(.dark *) {
  --ink: #eef2f9;
  --line: rgb(71 85 105 / 0.55);
  --field: rgb(15 23 42 / 0.55);
  --muted: #9aa8bd;
}
.studio-panel {
  min-width: 0;
  border: 1px solid var(--line);
  border-radius: 1.5rem;
  background: #fff;
  box-shadow:
    0 1px 2px rgb(20 33 61 / 0.04),
    0 18px 40px -28px rgb(20 33 61 / 0.35);
}
.studio-panel:is(.dark *) {
  @apply bg-dark-800;
}

/* ---------- settings ---------- */
.studio-settings {
  padding: 1.25rem 1.25rem 1.375rem;
}
.studio-form {
  display: flex;
  flex-direction: column;
  gap: 1rem;
  min-width: 0;
}
.studio-panel-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 0.75rem;
  padding-bottom: 0.875rem;
  border-bottom: 1px solid var(--line);
}
.studio-panel-head h2 {
  margin: 0;
  font-size: 1rem;
  font-weight: 700;
  color: var(--ink);
}
.studio-mode {
  padding: 0.1875rem 0.625rem;
  border-radius: 9999px;
  font-size: 0.75rem;
  font-weight: 600;
  @apply bg-primary-50 text-primary-700 dark:bg-primary-900/40 dark:text-primary-300;
}
.studio-count.is-over {
  @apply font-bold text-red-600 dark:text-red-400;
}
.studio-engine {
  max-width: 11rem;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 0.75rem;
  font-weight: 600;
  color: var(--muted);
}
.studio-field {
  display: flex;
  flex-direction: column;
  gap: 0.375rem;
  min-width: 0;
}
.studio-label {
  font-size: 0.75rem;
  font-weight: 650;
  color: var(--ink);
}
.studio-label-row {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 0.5rem;
}
.studio-sublabel {
  font-size: 0.6875rem;
  font-weight: 500;
  color: var(--muted);
}
.studio-count {
  font-size: 0.6875rem;
  font-weight: 500;
  font-variant-numeric: tabular-nums;
  color: var(--muted);
}
.studio-settings .input {
  width: 100%;
  border-color: var(--line);
  border-radius: 0.75rem;
  background-color: var(--field);
  font-size: 0.8125rem;
}
.studio-settings .input:focus {
  @apply border-primary-400 bg-white dark:bg-dark-900;
}
.studio-prompt {
  min-height: 8rem;
  resize: vertical;
  line-height: 1.6;
}
.studio-note,
.studio-hint {
  margin: -0.375rem 0 0;
  font-size: 0.6875rem;
  line-height: 1.5;
  color: var(--muted);
}
.studio-hint {
  margin: 0;
}
.studio-inline-links {
  display: flex;
  flex-wrap: wrap;
  gap: 0.25rem 1rem;
  margin-top: -0.5rem;
}
.studio-link {
  font-size: 0.75rem;
  font-weight: 600;
  text-decoration: underline;
  text-underline-offset: 3px;
  text-decoration-color: rgb(49 94 208 / 0.35);
  @apply text-primary-600 dark:text-primary-300;
}
.studio-link:hover:not(:disabled) {
  text-decoration-color: currentColor;
}
.studio-params {
  display: grid;
  gap: 0.625rem;
  min-width: 0;
  margin: 0;
  padding: 0.875rem;
  border: 1px solid var(--line);
  border-radius: 1rem;
  background: linear-gradient(180deg, rgb(246 248 252 / 0.7), transparent);
}
.studio-params:is(.dark *) {
  background: rgb(15 23 42 / 0.25);
}
.studio-params > legend {
  float: left;
  width: 100%;
  margin-bottom: 0.125rem;
  padding: 0;
}
.studio-params .input {
  background-color: #fff;
}
.studio-params .input:is(.dark *) {
  background-color: var(--field);
}
.studio-grid-2,
.studio-grid-3 {
  display: grid;
  gap: 0.5rem;
}
.studio-grid-2 {
  grid-template-columns: repeat(2, minmax(0, 1fr));
}
.studio-grid-3 {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}
.studio-segmented {
  display: flex;
  gap: 0.25rem;
  padding: 0.25rem;
  border-radius: 0.75rem;
  background: rgb(20 33 61 / 0.05);
}
.studio-segmented:is(.dark *) {
  background: rgb(0 0 0 / 0.25);
}
.studio-segmented button {
  flex: 1;
  padding: 0.375rem 0.5rem;
  border-radius: 0.5625rem;
  font-size: 0.75rem;
  font-weight: 600;
  color: var(--muted);
  transition:
    background-color 0.15s,
    color 0.15s;
}
.studio-segmented button.is-active {
  background: #fff;
  box-shadow: 0 1px 3px rgb(20 33 61 / 0.12);
  @apply text-primary-700;
}
.studio-segmented button.is-active:is(.dark *) {
  @apply bg-dark-700 text-primary-300;
}
.studio-drop {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  width: 100%;
  padding: 0.75rem;
  border: 1.5px dashed;
  border-radius: 1rem;
  transition:
    border-color 0.15s,
    background-color 0.15s;
  @apply border-primary-200 bg-primary-50/40 dark:border-primary-800 dark:bg-primary-900/10;
}
.studio-drop:hover:not(:disabled) {
  @apply border-primary-400 bg-primary-50;
}
.studio-drop:disabled {
  cursor: not-allowed;
  opacity: 0.6;
}
.studio-drop-icon {
  display: grid;
  flex-shrink: 0;
  place-items: center;
  width: 2.25rem;
  height: 2.25rem;
  border-radius: 0.75rem;
  font-size: 1.125rem;
  font-weight: 700;
  @apply bg-primary-100 text-primary-700 dark:bg-primary-900/40 dark:text-primary-300;
}
.studio-drop strong {
  display: block;
  font-size: 0.8125rem;
  font-weight: 650;
  color: var(--ink);
}
.studio-drop small {
  display: block;
  margin-top: 0.125rem;
  font-size: 0.6875rem;
  color: var(--muted);
}
.studio-thumbs {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem;
}
.studio-thumb {
  position: relative;
  display: grid;
  justify-items: center;
  gap: 0.125rem;
}
.studio-thumb img {
  width: 3.25rem;
  height: 3.25rem;
  border: 1px solid var(--line);
  border-radius: 0.75rem;
  object-fit: cover;
}
.studio-thumb-remove {
  position: absolute;
  top: -0.375rem;
  right: -0.375rem;
  display: grid;
  place-items: center;
  width: 1.25rem;
  height: 1.25rem;
  border: 2px solid #fff;
  border-radius: 9999px;
  background: var(--ink);
  color: #fff;
  font-size: 0.75rem;
  line-height: 1;
}
.studio-option {
  display: flex;
  align-items: flex-start;
  gap: 0.625rem;
  padding: 0.75rem;
  border: 1px solid var(--line);
  border-radius: 0.875rem;
  font-size: 0.75rem;
  line-height: 1.5;
  color: var(--ink);
  cursor: pointer;
}
.studio-option input {
  margin-top: 0.125rem;
  @apply rounded text-primary-600 focus:ring-primary-500;
}
.studio-error {
  overflow-wrap: anywhere;
  font-size: 0.8125rem;
  @apply text-red-600 dark:text-red-400;
}
.studio-submit {
  position: relative;
  width: 100%;
  padding: 0.8125rem 1rem;
  border-radius: 0.875rem;
  font-size: 0.9375rem;
  font-weight: 700;
  letter-spacing: 0.04em;
  color: #fff;
  background: linear-gradient(135deg, #4a7ee8 0%, #315ed0 55%, #284fb5 100%);
  box-shadow:
    0 1px 0 rgb(255 255 255 / 0.25) inset,
    0 12px 24px -14px rgb(40 79 181 / 0.75);
  transition:
    box-shadow 0.15s,
    filter 0.15s;
}
.studio-submit:hover:not(:disabled) {
  filter: brightness(1.05);
  box-shadow:
    0 1px 0 rgb(255 255 255 / 0.25) inset,
    0 16px 28px -14px rgb(40 79 181 / 0.85);
}
.studio-submit:disabled {
  cursor: not-allowed;
  filter: saturate(0.55);
  opacity: 0.55;
  box-shadow: none;
}
.studio-submit:focus-visible,
.studio-drop:focus-visible,
.studio-tool:focus-visible,
.studio-ideas button:focus-visible {
  outline: 2px solid theme('colors.primary.500');
  outline-offset: 2px;
}
.studio-billing {
  padding: 0.875rem;
  border-radius: 1rem;
  background: var(--field);
}
.studio-billing h3 {
  margin: 0 0 0.25rem;
  font-size: 0.75rem;
  font-weight: 700;
  color: var(--ink);
}
.studio-billing p {
  margin: 0;
  font-size: 0.6875rem;
  line-height: 1.6;
  color: var(--muted);
}
.studio-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 0.375rem;
  margin-top: 0.625rem;
}
.studio-chips span {
  padding: 0.1875rem 0.5rem;
  border: 1px solid var(--line);
  border-radius: 9999px;
  font-size: 0.6875rem;
  font-weight: 600;
  color: var(--ink);
  background: #fff;
}
.studio-chips span:is(.dark *) {
  background: transparent;
}

/* ---------- stage ---------- */
.studio-stage {
  display: flex;
  flex-direction: column;
  min-height: 0;
  overflow: hidden;
}
.studio-stage-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  padding: 0.875rem 1.25rem;
  border-bottom: 1px solid var(--line);
}
.studio-status {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  margin: 0;
  font-size: 0.875rem;
  font-weight: 700;
  color: var(--ink);
}
.studio-status-dot {
  width: 0.5rem;
  height: 0.5rem;
  border-radius: 9999px;
  box-shadow: 0 0 0 4px rgb(49 94 208 / 0.14);
  @apply bg-primary-500;
}
.studio-status-dot.is-busy {
  animation: studio-pulse 1.4s ease-in-out infinite;
}
@keyframes studio-pulse {
  50% {
    box-shadow: 0 0 0 7px rgb(49 94 208 / 0.05);
  }
}
@media (prefers-reduced-motion: reduce) {
  .studio-status-dot.is-busy {
    animation: none;
  }
}
.studio-stage-tools {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
  min-width: 0;
}
.studio-thread-select {
  width: auto;
  max-width: 15rem;
  padding-top: 0.3125rem;
  padding-bottom: 0.3125rem;
  border-color: var(--line);
  border-radius: 0.625rem;
  font-size: 0.75rem;
}
.studio-tool {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  padding: 0.3125rem 0.75rem;
  border: 1px solid var(--line);
  border-radius: 0.625rem;
  font-size: 0.75rem;
  font-weight: 600;
  color: var(--ink);
  background: #fff;
  transition: border-color 0.15s;
}
.studio-tool:is(.dark *) {
  background: transparent;
}
.studio-tool:hover:not(:disabled) {
  @apply border-primary-300;
}
.studio-tool:disabled {
  cursor: not-allowed;
  opacity: 0.5;
}
.studio-transcript {
  flex: 1;
  min-height: 24rem;
  padding: 1rem;
  overflow-y: auto;
}
.studio-canvas {
  position: relative;
  display: grid;
  place-items: center;
  height: 100%;
  min-height: 22rem;
  padding: 2rem 1rem 3.5rem;
  border: 1px solid var(--line);
  border-radius: 1.125rem;
  background-color: #fbfcfe;
  background-image:
    radial-gradient(ellipse at 50% 45%, rgb(255 255 255 / 0.95) 0, rgb(255 255 255 / 0) 60%),
    linear-gradient(rgb(49 94 208 / 0.07) 1px, transparent 1px),
    linear-gradient(90deg, rgb(49 94 208 / 0.07) 1px, transparent 1px);
  background-size:
    100% 100%,
    28px 28px,
    28px 28px;
}
.studio-canvas:is(.dark *) {
  background-color: rgb(15 23 42 / 0.4);
  background-image:
    linear-gradient(rgb(148 163 184 / 0.08) 1px, transparent 1px),
    linear-gradient(90deg, rgb(148 163 184 / 0.08) 1px, transparent 1px);
  background-size:
    28px 28px,
    28px 28px;
}
.studio-canvas-card {
  display: grid;
  justify-items: center;
  gap: 0.5rem;
  width: min(100%, 24rem);
  padding: 1.75rem 1.5rem;
  border: 1px solid var(--line);
  border-radius: 1.25rem;
  text-align: center;
  background: rgb(255 255 255 / 0.92);
  box-shadow: 0 20px 44px -30px rgb(20 33 61 / 0.45);
  backdrop-filter: blur(6px);
}
.studio-canvas-card:is(.dark *) {
  @apply bg-dark-800/90;
}
.studio-canvas-mark {
  display: grid;
  place-items: center;
  width: 2.75rem;
  height: 2.75rem;
  border-radius: 0.875rem;
  font-size: 1.25rem;
  @apply bg-primary-50 text-primary-600 dark:bg-primary-900/30 dark:text-primary-300;
}
.studio-canvas-card h2 {
  margin: 0.25rem 0 0;
  font-size: 1.125rem;
  font-weight: 700;
  color: var(--ink);
}
.studio-canvas-card p {
  margin: 0;
  font-size: 0.8125rem;
  line-height: 1.6;
  color: var(--muted);
}
.studio-ideas {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 0.375rem;
  margin-top: 0.5rem;
}
.studio-ideas button {
  padding: 0.3125rem 0.75rem;
  border: 1px solid var(--line);
  border-radius: 9999px;
  font-size: 0.75rem;
  font-weight: 600;
  color: var(--ink);
  background: #fff;
  transition: border-color 0.15s;
}
.studio-ideas button:is(.dark *) {
  background: transparent;
}
.studio-ideas button:hover:not(:disabled) {
  @apply border-primary-300 text-primary-700 dark:text-primary-300;
}
.studio-spec {
  position: absolute;
  bottom: 1rem;
  left: 1rem;
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  padding: 0.3125rem 0.75rem 0.3125rem 0.625rem;
  border: 1px solid var(--line);
  border-radius: 9999px;
  font-size: 0.6875rem;
  font-weight: 600;
  color: var(--ink);
  background: #fff;
}
.studio-spec::before {
  content: '';
  width: 0.375rem;
  height: 0.375rem;
  border-radius: 9999px;
  @apply bg-primary-500;
}
.studio-spec:is(.dark *) {
  @apply bg-dark-800;
}
.studio-results {
  display: grid;
  gap: 0.875rem;
  max-width: 56rem;
  margin: 0 auto;
}
.studio-turn {
  display: grid;
  gap: 0.75rem;
  padding: 1rem 1.125rem;
  border: 1px solid var(--line);
  border-radius: 1.125rem;
  background: #fff;
}
.studio-turn:is(.dark *) {
  background: rgb(15 23 42 / 0.3);
}
.studio-turn-prompt {
  min-width: 0;
  margin: 0;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
  font-size: 0.875rem;
  line-height: 1.7;
  color: var(--ink);
}
.studio-turn-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.375rem;
  margin: 0;
}
.studio-model-chip,
.studio-state {
  padding: 0.125rem 0.5rem;
  border-radius: 9999px;
  font-size: 0.6875rem;
  font-weight: 600;
}
.studio-model-chip {
  color: var(--muted);
  background: var(--field);
}
.studio-state {
  @apply bg-primary-50 text-primary-700 dark:bg-primary-900/30 dark:text-primary-300;
}
.studio-state.is-ready {
  @apply bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300;
}
.studio-state.is-failed {
  @apply bg-red-50 text-red-700 dark:bg-red-900/30 dark:text-red-300;
}
.studio-images {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 15rem), 1fr));
  gap: 0.75rem;
}
.studio-images figure {
  display: grid;
  gap: 0.375rem;
  margin: 0;
}
.studio-images img {
  width: 100%;
  max-height: 28rem;
  border: 1px solid var(--line);
  border-radius: 0.875rem;
  object-fit: contain;
  background: var(--field);
}
.studio-video {
  max-height: 26rem;
  max-width: 100%;
  border-radius: 0.875rem;
}

@media (min-width: 1024px) {
  .studio-workspace {
    height: max(40rem, calc(100dvh - 15rem));
    grid-template-columns: 23rem minmax(0, 1fr);
    grid-template-rows: minmax(0, 1fr);
  }
  .studio-settings {
    min-height: 0;
    overflow-y: auto;
    scrollbar-gutter: stable;
  }
  .studio-transcript {
    min-height: 0;
  }
}
</style>
<style scoped src="./chatMobile.css"></style>
<style scoped src="./studioMobile.css"></style>
