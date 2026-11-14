<script setup lang="ts">
defineProps<{
 sourceText:string;
 options:string[];
 selected:string;
 result:{correct:boolean;correctTranslation:string;xpEarned:number}|null;
 busy:boolean;
}>();
defineEmits<{choose:[translation:string];next:[]}>();
</script>
<template>
 <div class="translation-exercise">
  <div class="lesson-prompt">Прочитайте слово или фразу на исходном языке</div>
  <div class="bashkir-text">{{ sourceText }}</div>
  <div class="translation-label">ВЫБЕРИТЕ ПРАВИЛЬНЫЙ ПЕРЕВОД</div>
  <div class="answer-options">
   <button v-for="(option,index) in options" :key="option" class="btn btn-outline answer-option"
    :class="{'answer-correct':result && ((result.correct && option===selected) || option===result.correctTranslation),'answer-incorrect':result && !result.correct && option===selected}"
    :disabled="busy || !!result" @click="$emit('choose',option)">
    <span class="option-letter">{{ index===0 ? 'А' : 'Б' }}</span>{{ option }}
   </button>
  </div>
  <div v-if="result" class="answer-feedback" :class="result.correct ? 'feedback-correct':'feedback-incorrect'" role="status" aria-live="polite">
   <h3>{{ result.correct ? 'Правильно!' : 'Неправильно' }}</h3>
   <p>Правильный перевод: <strong>{{ result.correctTranslation }}</strong></p>
   <p v-if="result.xpEarned>0" class="earned">+{{ result.xpEarned }} XP</p>
   <button class="btn btn-primary" :disabled="busy" @click="$emit('next')">Следующий перевод</button>
  </div>
 </div>
</template>
